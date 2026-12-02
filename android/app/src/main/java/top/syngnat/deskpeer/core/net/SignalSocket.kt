package top.syngnat.deskpeer.core.net

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.channels.ReceiveChannel
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.decodeFromString
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import top.syngnat.deskpeer.core.model.Envelope
import top.syngnat.deskpeer.core.model.Wire
import java.util.concurrent.TimeUnit

sealed interface SignalEvent {
    data class Message(val envelope: Envelope) : SignalEvent
    data class Closed(val code: Int, val reason: String) : SignalEvent
    data class Failed(val error: Throwable) : SignalEvent
}

class SignalSocket private constructor(
    private val socket: WebSocket,
    private val client: OkHttpClient,
    private val ownsClient: Boolean,
    private val eventsChannel: Channel<SignalEvent>,
) {
    val events: ReceiveChannel<SignalEvent> = eventsChannel

    suspend fun send(envelope: Envelope): Boolean {
        return socket.send(Wire.json.encodeToString(Envelope.serializer(), envelope))
    }

    fun close(code: Int = 1000, reason: String = "bye") {
        socket.close(code, reason)
        eventsChannel.close()
        if (ownsClient) {
            client.connectionPool.evictAll()
            client.dispatcher.executorService.shutdown()
        }
    }

    fun cancel() {
        socket.cancel()
        eventsChannel.close()
        if (ownsClient) {
            client.connectionPool.evictAll()
            client.dispatcher.executorService.shutdown()
        }
    }

    companion object {
        suspend fun connect(
            url: String,
            token: String,
            baseClient: OkHttpClient? = null,
        ): SignalSocket {
            val ownsClient = baseClient == null
            val client = (baseClient?.newBuilder() ?: OkHttpClient.Builder())
                .connectTimeout(12, TimeUnit.SECONDS)
                .readTimeout(0, TimeUnit.MILLISECONDS)
                .callTimeout(0, TimeUnit.MILLISECONDS)
                .pingInterval(20, TimeUnit.SECONDS)
                .build()
            val request = Request.Builder()
                .url(url)
                .header("Authorization", "Bearer $token")
                .header("Sec-WebSocket-Protocol", Wire.SUBPROTOCOL)
                .header("User-Agent", "DeskPeer-Android/${top.syngnat.deskpeer.BuildConfig.ANDROID_VERSION_NAME}")
                .build()

            val opened = CompletableDeferred<Unit>()
            val events = Channel<SignalEvent>(Channel.UNLIMITED)
            val listener = object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    opened.complete(Unit)
                }

                override fun onMessage(webSocket: WebSocket, text: String) {
                    val envelope = runCatching {
                        Wire.json.decodeFromString<Envelope>(text)
                    }.getOrElse {
                        events.trySend(SignalEvent.Failed(it))
                        return
                    }
                    events.trySend(SignalEvent.Message(envelope))
                }

                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                    webSocket.close(code, reason)
                    events.trySend(SignalEvent.Closed(code, reason))
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    events.trySend(SignalEvent.Closed(code, reason))
                    events.close()
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    val failure = if (response?.code == 401) {
                        ApiException(401, "unauthorized", "WebSocket unauthorized")
                    } else {
                        t
                    }
                    events.trySend(SignalEvent.Failed(failure))
                    events.close()
                    if (!opened.isCompleted) opened.completeExceptionally(failure)
                }
            }

            val webSocket = client.newWebSocket(request, listener)
            return try {
                withTimeout(15_000) { opened.await() }
                SignalSocket(webSocket, client, ownsClient, events)
            } catch (error: Throwable) {
                webSocket.cancel()
                events.close()
                if (ownsClient) {
                    client.connectionPool.evictAll()
                    client.dispatcher.executorService.shutdown()
                }
                throw error
            }
        }
    }
}
