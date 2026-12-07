package top.syngnat.deskpeer

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.CustomIceConstants
import top.syngnat.deskpeer.core.model.CustomIceResponse
import top.syngnat.deskpeer.core.model.CustomTurnNodeView
import top.syngnat.deskpeer.core.model.IceCredentials
import top.syngnat.deskpeer.core.model.TurnNodeInfo
import top.syngnat.deskpeer.core.net.NatProbe
import top.syngnat.deskpeer.core.session.CommitNodeResult
import top.syngnat.deskpeer.core.session.CustomTurnNodeEditorState
import top.syngnat.deskpeer.core.session.DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS
import top.syngnat.deskpeer.core.session.IceServerSpec
import top.syngnat.deskpeer.core.session.PrepareCustomIceSubmitResult
import top.syngnat.deskpeer.core.session.TurnNodeProbeResult
import top.syngnat.deskpeer.core.session.applySessionBitrateSelection
import top.syngnat.deskpeer.core.session.buildCustomTurnNodeInput
import top.syngnat.deskpeer.core.session.buildDisplayTurnNodes
import top.syngnat.deskpeer.core.session.buildIceServerSpecs
import top.syngnat.deskpeer.core.session.buildIceServerSpecsForUrls
import top.syngnat.deskpeer.core.session.commitCustomTurnNodeEditor
import top.syngnat.deskpeer.core.session.customTurnNodeDraftsFrom
import top.syngnat.deskpeer.core.session.extractTurnNodes
import top.syngnat.deskpeer.core.session.formatBandwidthBadge
import top.syngnat.deskpeer.core.session.isSharpTextDisabledForRelay
import top.syngnat.deskpeer.core.session.normalizeTurnHost
import top.syngnat.deskpeer.core.session.parseBandwidthMbpsToKbps
import top.syngnat.deskpeer.core.session.parseStunUrlsInput
import top.syngnat.deskpeer.core.session.prepareCustomIceSubmit
import top.syngnat.deskpeer.core.session.probeTurnNodes
import top.syngnat.deskpeer.core.session.resolveActiveTurnMaxKbps
import top.syngnat.deskpeer.core.session.resolveEffectiveMaxBitrateKbps
import top.syngnat.deskpeer.core.session.resolveSessionBitrateDisplayState
import top.syngnat.deskpeer.core.session.resolveSessionBitrateRange
import top.syngnat.deskpeer.core.session.selectTurnCredentials
import top.syngnat.deskpeer.core.session.turnNodeMaxKbps
import top.syngnat.deskpeer.core.session.turnVideoPayloadCapKbps
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread

class TurnNodeSelectorTest {
    @Test fun normalizeTurnHostStripsBracketsAndRejectsInvalidInputs() {
        assertEquals("", normalizeTurnHost(null))
        assertEquals("", normalizeTurnHost("   "))
        assertEquals("43.139.148.5", normalizeTurnHost(" 43.139.148.5 "))
        assertEquals("turn.example.com", normalizeTurnHost("TURN.Example.COM"))
        assertEquals("2001:db8::1", normalizeTurnHost(" [2001:DB8::1] "))
        assertEquals("", normalizeTurnHost("bad host"))
        assertEquals("", normalizeTurnHost("host/path"))
        assertEquals("", normalizeTurnHost("host?query=1"))
        assertEquals("", normalizeTurnHost("host#frag"))
        assertEquals("", normalizeTurnHost("user@host"))
        assertEquals("", normalizeTurnHost("a".repeat(254)))
        assertEquals("a".repeat(253), normalizeTurnHost("a".repeat(253)))
    }

    @Test fun extractTurnNodesHandlesLegacyUrlsAndStructuredTurnNodes() {
        val legacy = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "stuns:43.139.148.5:5349",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
                "turns:129.204.155.85:5349?transport=tcp",
                "turn:129.204.155.85:3478?transport=udp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 12345L,
        )
        val legacyNodes = extractTurnNodes(legacy)
        assertEquals(2, legacyNodes.size)
        assertEquals("43.139.148.5", legacyNodes[0].host)
        assertEquals("43.139.148.5", legacyNodes[0].displayName())
        assertEquals(2, legacyNodes[0].urls.size)
        assertEquals("129.204.155.85", legacyNodes[1].host)
        assertEquals(2, legacyNodes[1].urls.size)

        val structured = legacy.copy(
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "43.139.148.5",
                    label = "广州 1",
                    urls = listOf("turn:43.139.148.5:3478?transport=udp"),
                    maxKbps = 3200,
                ),
                TurnNodeInfo(
                    host = "129.204.155.85",
                    label = "广州 MH",
                    urls = listOf("turn:129.204.155.85:3478?transport=udp"),
                    maxKbps = 2400,
                ),
            ),
        )
        val structuredNodes = extractTurnNodes(structured)
        assertEquals(2, structuredNodes.size)
        assertEquals("广州 1", structuredNodes[0].displayName())
        assertEquals(3200, structuredNodes[0].maxKbps)
        assertEquals("广州 MH", structuredNodes[1].displayName())
        assertEquals(2400, structuredNodes[1].maxKbps)
    }

    @Test fun selectTurnCredentialsCoversAutoManualStaleAndUnreachableFallback() {
        val creds = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "stun:129.204.155.85:3478",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
                "turn:129.204.155.85:3478?transport=udp",
                "turn:129.204.155.85:3478?transport=tcp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "43.139.148.5",
                    label = "广州 1",
                    urls = listOf(
                        "turn:43.139.148.5:3478?transport=udp",
                        "turn:43.139.148.5:3478?transport=tcp",
                    ),
                ),
                TurnNodeInfo(
                    host = "129.204.155.85",
                    label = "广州 MH",
                    urls = listOf(
                        "turn:129.204.155.85:3478?transport=udp",
                        "turn:129.204.155.85:3478?transport=tcp",
                    ),
                ),
            ),
        )
        val probes = listOf(
            TurnNodeProbeResult(host = "43.139.148.5", reachable = true, rttMs = 35, transport = "udp"),
            TurnNodeProbeResult(host = "129.204.155.85", reachable = true, rttMs = 9, transport = "udp"),
        )

        // Auto picks lowest-RTT reachable node and preserves all STUN URLs.
        val (autoCreds, autoHost) = selectTurnCredentials(creds, "", probes)
        assertEquals("129.204.155.85", autoHost)
        assertEquals(
            listOf(
                "stun:43.139.148.5:3478",
                "stun:129.204.155.85:3478",
                "turn:129.204.155.85:3478?transport=udp",
                "turn:129.204.155.85:3478?transport=tcp",
            ),
            autoCreds.urls,
        )
        assertEquals(1, autoCreds.turnNodes.size)
        assertEquals("129.204.155.85", autoCreds.turnNodes.first().host)

        // Tie-break prefers UDP over TCP at equal RTT.
        val tieProbes = listOf(
            TurnNodeProbeResult(host = "43.139.148.5", reachable = true, rttMs = 20, transport = "tcp"),
            TurnNodeProbeResult(host = "129.204.155.85", reachable = true, rttMs = 20, transport = "udp"),
        )
        val (_, tieHost) = selectTurnCredentials(creds, "", tieProbes)
        assertEquals("129.204.155.85", tieHost)

        // Manual pins requested node even if slower.
        val (manualCreds, manualHost) = selectTurnCredentials(creds, "43.139.148.5", probes)
        assertEquals("43.139.148.5", manualHost)
        assertEquals(
            listOf(
                "stun:43.139.148.5:3478",
                "stun:129.204.155.85:3478",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
            ),
            manualCreds.urls,
        )

        // Stale manual host falls back to Auto lowest-RTT node.
        val (staleCreds, staleHost) = selectTurnCredentials(creds, "9.9.9.9", probes)
        assertEquals("129.204.155.85", staleHost)
        assertEquals(autoCreds.urls, staleCreds.urls)

        // Unreachable probes preserve all configured URLs as fallback.
        val (fallbackCreds, fallbackHost) = selectTurnCredentials(
            creds,
            "",
            listOf(
                TurnNodeProbeResult(host = "43.139.148.5", reachable = false),
                TurnNodeProbeResult(host = "129.204.155.85", reachable = false),
            ),
        )
        assertEquals("", fallbackHost)
        assertEquals(creds.urls, fallbackCreds.urls)
    }

    @Test fun buildDisplayTurnNodesAppendsStalePreferredHost() {
        val nodes = listOf(TurnNodeInfo(host = "43.139.148.5", label = "广州 1"))
        val unchanged = buildDisplayTurnNodes(nodes, "43.139.148.5")
        assertEquals(1, unchanged.size)

        val withStale = buildDisplayTurnNodes(nodes, "9.9.9.9")
        assertEquals(2, withStale.size)
        assertEquals("9.9.9.9", withStale[1].host)
        assertEquals("9.9.9.9", withStale[1].displayName())
    }

    @Test fun repairFakeIceCredentialsRewritesTurnNodesConsistently() {
        val creds = IceCredentials(
            urls = listOf(
                "stun:stun.example.com:3478",
                "turn:turn.example.com:3478?transport=udp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "turn.example.com",
                    label = "Edge",
                    urls = listOf("turn:turn.example.com:3478?transport=udp"),
                    maxKbps = 16000,
                ),
            ),
        )
        val repaired = NatProbe.repairFakeIceCredentials(creds) { host ->
            when (host) {
                "turn.example.com" -> listOf("198.18.0.10")
                "stun.example.com" -> listOf("203.0.113.5")
                else -> emptyList()
            }
        }
        assertEquals(
            listOf(
                "stun:stun.example.com:3478",
                "turn:203.0.113.5:3478?transport=udp",
            ),
            repaired.urls,
        )
        assertEquals("203.0.113.5", repaired.turnNodes.single().host)
        assertEquals(listOf("turn:203.0.113.5:3478?transport=udp"), repaired.turnNodes.single().urls)
        assertEquals(16000, repaired.turnNodes.single().maxKbps)
    }

    @Test fun perNodeCredentialsAndCustomFlagArePreservedThroughExtractSelectAndRepair() {
        val creds = IceCredentials(
            urls = listOf(
                "stun:203.0.113.50:3478",
                "turn:203.0.113.50:3478?transport=udp",
                "turn:203.0.113.50:3478?transport=tcp",
                "turn:43.139.148.5:3478?transport=udp",
            ),
            username = "official-u",
            credential = "official-c",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "203.0.113.50",
                    label = "My HK 200M",
                    urls = listOf("turn:203.0.113.50:3478?transport=udp"),
                    maxKbps = 200000,
                    username = "custom-u",
                    credential = "custom-c",
                    custom = true,
                ),
                TurnNodeInfo(
                    host = "203.0.113.50",
                    urls = listOf("turn:203.0.113.50:3478?transport=tcp"),
                ),
                TurnNodeInfo(
                    host = "43.139.148.5",
                    label = "Official GZ",
                    urls = listOf("turn:43.139.148.5:3478?transport=udp"),
                    maxKbps = 3200,
                ),
            ),
        )

        val extracted = extractTurnNodes(creds)
        assertEquals(2, extracted.size)
        assertEquals("203.0.113.50", extracted[0].host)
        assertEquals(2, extracted[0].urls.size)
        assertEquals("custom-u", extracted[0].username)
        assertEquals("custom-c", extracted[0].credential)
        assertTrue(extracted[0].custom)
        assertEquals("", extracted[1].username)
        assertFalse(extracted[1].custom)

        // Selecting the custom node updates both filtered turnNodes and top-level credentials.
        val (selectedCustom, customHost) = selectTurnCredentials(creds, "203.0.113.50", emptyList())
        assertEquals("203.0.113.50", customHost)
        assertEquals("custom-u", selectedCustom.username)
        assertEquals("custom-c", selectedCustom.credential)
        assertEquals(1, selectedCustom.turnNodes.size)
        assertEquals("custom-u", selectedCustom.turnNodes.single().username)
        assertEquals("custom-c", selectedCustom.turnNodes.single().credential)
        assertTrue(selectedCustom.turnNodes.single().custom)
        assertEquals(2, selectedCustom.turnNodes.single().urls.size)

        // Selecting the official node without per-node credentials preserves top-level credentials.
        val (selectedOfficial, officialHost) = selectTurnCredentials(creds, "43.139.148.5", emptyList())
        assertEquals("43.139.148.5", officialHost)
        assertEquals("official-u", selectedOfficial.username)
        assertEquals("official-c", selectedOfficial.credential)
        assertFalse(selectedOfficial.turnNodes.single().custom)

        // Fake-IP repair preserves per-node username, credential, and custom flag.
        val fakeCreds = IceCredentials(
            urls = listOf("turn:turn.custom.example:3478?transport=udp"),
            username = "official-u",
            credential = "official-c",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "turn.custom.example",
                    label = "Custom",
                    urls = listOf("turn:turn.custom.example:3478?transport=udp"),
                    maxKbps = 200000,
                    username = "custom-u",
                    credential = "custom-c",
                    custom = true,
                ),
            ),
        )
        val repaired = NatProbe.repairFakeIceCredentials(fakeCreds) { host ->
            when (host) {
                "turn.custom.example" -> listOf("198.18.0.20")
                "stun.custom.example" -> listOf("203.0.113.99")
                else -> emptyList()
            }
        }
        assertEquals("203.0.113.99", repaired.turnNodes.single().host)
        assertEquals("custom-u", repaired.turnNodes.single().username)
        assertEquals("custom-c", repaired.turnNodes.single().credential)
        assertTrue(repaired.turnNodes.single().custom)
    }

    @Test fun buildIceServerSpecsGroupsPerNodeCredentialsAndPreservesLegacyBehavior() {
        // 1. Legacy credentials without per-node credentials keep per-URL top-level behavior.
        val legacyCreds = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
            ),
            username = "legacy-u",
            credential = "legacy-c",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "43.139.148.5",
                    urls = listOf(
                        "turn:43.139.148.5:3478?transport=udp",
                        "turn:43.139.148.5:3478?transport=tcp",
                    ),
                ),
            ),
        )
        val legacyMixed = buildIceServerSpecsForUrls(legacyCreds.urls, legacyCreds)
        assertEquals(
            listOf(
                IceServerSpec(listOf("stun:43.139.148.5:3478")),
                IceServerSpec(listOf("turn:43.139.148.5:3478?transport=udp"), "legacy-u", "legacy-c"),
                IceServerSpec(listOf("turn:43.139.148.5:3478?transport=tcp"), "legacy-u", "legacy-c"),
            ),
            legacyMixed,
        )

        // 2. Per-node credentials emit separate TURN IceServerSpecs per node alongside STUN servers,
        //    falling back to top-level credentials for nodes without per-node credentials or uncovered URLs.
        val mergedCreds = IceCredentials(
            urls = listOf(
                "stun:203.0.113.50:3478",
                "turn:203.0.113.50:3478?transport=udp",
                "turn:203.0.113.50:3478?transport=tcp",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:129.204.155.85:3478?transport=udp",
            ),
            username = "official-u",
            credential = "official-c",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "203.0.113.50",
                    label = "Custom HK",
                    urls = listOf(
                        "turn:203.0.113.50:3478?transport=udp",
                        "turn:203.0.113.50:3478?transport=tcp",
                    ),
                    username = "custom-u",
                    credential = "custom-c",
                    custom = true,
                ),
                TurnNodeInfo(
                    host = "43.139.148.5",
                    label = "Official GZ",
                    urls = listOf("turn:43.139.148.5:3478?transport=udp"),
                ),
            ),
        )
        val mergedAll = buildIceServerSpecsForUrls(mergedCreds.urls, mergedCreds)
        assertEquals(
            listOf(
                IceServerSpec(listOf("stun:203.0.113.50:3478")),
                IceServerSpec(
                    listOf("turn:203.0.113.50:3478?transport=udp", "turn:203.0.113.50:3478?transport=tcp"),
                    "custom-u",
                    "custom-c",
                ),
                IceServerSpec(listOf("turn:43.139.148.5:3478?transport=udp"), "official-u", "official-c"),
                IceServerSpec(listOf("turn:129.204.155.85:3478?transport=udp"), "official-u", "official-c"),
            ),
            mergedAll,
        )

        // 3. P2P mode (forceTurn = false) returns STUN-only specs with no credentials.
        val p2pOnly = buildIceServerSpecs(mergedCreds, forceTurn = false)
        assertEquals(listOf(IceServerSpec(listOf("stun:203.0.113.50:3478"))), p2pOnly)

        // 4. Relay mode (forceTurn = true) returns TURN-only specs with per-node credentials.
        val relayOnly = buildIceServerSpecs(mergedCreds, forceTurn = true)
        assertEquals(3, relayOnly.size)
        assertEquals("custom-u", relayOnly[0].username)
        assertEquals("custom-c", relayOnly[0].credential)
        assertEquals("official-u", relayOnly[1].username)
        assertEquals("official-u", relayOnly[2].username)
    }

    @Test fun customIceFormHelperConvertsDraftsBandwidthAndBuildsRequests() {
        assertEquals(0, parseBandwidthMbpsToKbps(""))
        assertEquals(0, parseBandwidthMbpsToKbps("0"))
        assertEquals(200_000, parseBandwidthMbpsToKbps("200"))
        assertEquals(2_400, parseBandwidthMbpsToKbps("2.4"))
        assertEquals(null, parseBandwidthMbpsToKbps("-5"))
        assertEquals(null, parseBandwidthMbpsToKbps("0.5"))
        assertEquals(null, parseBandwidthMbpsToKbps("1001"))
        assertEquals(null, parseBandwidthMbpsToKbps("abc"))
        assertEquals("200 Mbps", formatBandwidthBadge(200_000))
        assertEquals("2.4 Mbps", formatBandwidthBadge(2_400))
        assertEquals(null, formatBandwidthBadge(0))
        assertEquals(listOf("stun:1.2.3.4:3478", "stun:5.6.7.8:3478"), parseStunUrlsInput("stun:1.2.3.4:3478, stun:5.6.7.8:3478 , stun:1.2.3.4:3478"))

        val resp = CustomIceResponse(
            mode = CustomIceConstants.MODE_MERGE,
            stunUrls = listOf("stun:203.0.113.50:3478"),
            turnNodes = listOf(
                CustomTurnNodeView(
                    host = "203.0.113.50",
                    label = "My HK 200M",
                    urls = listOf(
                        "turn:203.0.113.50:3478?transport=udp",
                        "turn:203.0.113.50:3478?transport=tcp",
                    ),
                    maxKbps = 200_000,
                    authType = CustomIceConstants.AUTH_SECRET,
                    hasSecret = true,
                ),
            ),
        )
        val drafts = customTurnNodeDraftsFrom(resp)
        assertEquals(1, drafts.size)
        assertEquals("203.0.113.50", drafts[0].address)
        assertEquals("200", drafts[0].maxMbpsText)
        assertTrue(drafts[0].hasUneditedSavedCredential)

        // Editing label while keeping secret blank preserves hasSavedSecret and sends blank authSecret to keep server secret.
        val editing = CustomTurnNodeEditorState.fromDraft(drafts[0]).copy(label = "HK Renamed")
        val committed = commitCustomTurnNodeEditor(drafts, editing) as CommitNodeResult.Success
        assertEquals(1, committed.nodes.size)
        assertEquals("HK Renamed", committed.nodes[0].label)
        assertTrue(committed.nodes[0].hasSavedSecret)
        val nodeInput = buildCustomTurnNodeInput(committed.nodes[0])!!
        assertEquals("203.0.113.50", nodeInput.host)
        assertTrue(nodeInput.urls.isEmpty())
        assertEquals(200_000, nodeInput.maxKbps)
        assertEquals("", nodeInput.authSecret)

        // Auto-commits pending editor entry when saving directly with comma-separated turn: URLs.
        val pendingEditor = CustomTurnNodeEditorState(
            address = "turns:relay.example.com:5349?transport=tcp, turn:relay.example.com:3478?transport=udp",
            label = "Static TLS",
            mbpsText = "50",
            authType = CustomIceConstants.AUTH_STATIC,
            username = "bob",
            password = "secret-password",
        )
        val prep = prepareCustomIceSubmit(CustomIceConstants.MODE_CUSTOM_ONLY, "", emptyList(), pendingEditor)
        assertTrue(prep is PrepareCustomIceSubmitResult.Ready)
        val ready = prep as PrepareCustomIceSubmitResult.Ready
        assertEquals(CustomIceConstants.MODE_CUSTOM_ONLY, ready.request.mode)
        assertEquals(1, ready.request.turnNodes.size)
        assertEquals("", ready.request.turnNodes[0].host)
        assertEquals(
            listOf("turns:relay.example.com:5349?transport=tcp", "turn:relay.example.com:3478?transport=udp"),
            ready.request.turnNodes[0].urls,
        )
        assertEquals(50_000, ready.request.turnNodes[0].maxKbps)
        assertEquals("bob", ready.request.turnNodes[0].username)
        assertEquals("secret-password", ready.request.turnNodes[0].password)

        // Rejects enabled mode with no STUN or TURN entries.
        val missing = prepareCustomIceSubmit(CustomIceConstants.MODE_CUSTOM_ONLY, "", emptyList(), CustomTurnNodeEditorState())
        assertEquals(PrepareCustomIceSubmitResult.ServerRequired, missing)
    }

    @Test fun turnNodeMaxKbpsResolvesPerNodeAndConservativeMinimum() {
        val emptyCreds = IceCredentials(urls = emptyList(), username = "", credential = "", expiresAt = 0L)
        assertEquals(0, turnNodeMaxKbps(emptyCreds, ""))
        assertEquals(0, turnNodeMaxKbps(emptyCreds, "43.139.148.5"))

        val creds = IceCredentials(
            urls = emptyList(),
            username = "u",
            credential = "p",
            expiresAt = 0L,
            turnNodes = listOf(
                TurnNodeInfo(host = "129.204.155.85", label = "3M", maxKbps = 2400),
                TurnNodeInfo(host = "43.139.148.5", label = "4M", maxKbps = 3200),
                TurnNodeInfo(host = "10.0.0.20", label = "20M", maxKbps = 16000),
                TurnNodeInfo(host = "10.0.0.200", label = "200M", maxKbps = 160000),
                TurnNodeInfo(host = "10.0.1.0", label = "1G", maxKbps = 800000),
            ),
        )
        assertEquals(2400, turnNodeMaxKbps(creds, "129.204.155.85"))
        assertEquals(3200, turnNodeMaxKbps(creds, "43.139.148.5"))
        assertEquals(16000, turnNodeMaxKbps(creds, "10.0.0.20"))
        assertEquals(160000, turnNodeMaxKbps(creds, "10.0.0.200"))
        assertEquals(800000, turnNodeMaxKbps(creds, "10.0.1.0"))
        // Empty host returns conservative minimum across all nodes when all have valid caps.
        assertEquals(2400, turnNodeMaxKbps(creds, ""))
        // Unknown host returns 0 directly; resolveActiveTurnMaxKbps falls back to preferred then min.
        assertEquals(0, turnNodeMaxKbps(creds, "9.9.9.9"))
        assertEquals(160000, resolveActiveTurnMaxKbps(creds, "9.9.9.9", "10.0.0.200"))
        assertEquals(2400, resolveActiveTurnMaxKbps(creds, "", ""))

        // If any node omits maxKbps or is out of bounds, empty host returns 0.
        val mixed = creds.copy(
            turnNodes = listOf(
                TurnNodeInfo(host = "129.204.155.85", maxKbps = 2400),
                TurnNodeInfo(host = "43.139.148.5", maxKbps = 0),
                TurnNodeInfo(host = "10.0.0.9", maxKbps = 500),
                TurnNodeInfo(host = "10.0.0.10", maxKbps = 2_000_000),
            ),
        )
        assertEquals(2400, turnNodeMaxKbps(mixed, "129.204.155.85"))
        assertEquals(0, turnNodeMaxKbps(mixed, "43.139.148.5"))
        assertEquals(0, turnNodeMaxKbps(mixed, "10.0.0.9"))
        assertEquals(0, turnNodeMaxKbps(mixed, "10.0.0.10"))
        assertEquals(0, turnNodeMaxKbps(mixed, ""))
        // Matched node with unset maxKbps stays 0 (does not borrow another node's cap).
        assertEquals(0, resolveActiveTurnMaxKbps(mixed, "43.139.148.5", "129.204.155.85"))

        // selectTurnCredentials preserves maxKbps on the filtered node.
        val withUrls = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "turn:129.204.155.85:3478?transport=udp",
                "turn:10.0.0.200:3478?transport=udp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 0L,
            turnNodes = listOf(
                TurnNodeInfo(host = "129.204.155.85", label = "3M", urls = listOf("turn:129.204.155.85:3478?transport=udp"), maxKbps = 2400),
                TurnNodeInfo(host = "10.0.0.200", label = "200M", urls = listOf("turn:10.0.0.200:3478?transport=udp"), maxKbps = 160000),
            ),
        )
        val (selected200M, host200M) = selectTurnCredentials(withUrls, "10.0.0.200", emptyList())
        assertEquals("10.0.0.200", host200M)
        assertEquals(160000, selected200M.turnNodes.single().maxKbps)
    }

    @Test fun uncappedCustomTurnNodeResolvesToDefaultHighBandwidthCap() {
        val creds = IceCredentials(
            urls = emptyList(),
            username = "u",
            credential = "p",
            expiresAt = 0L,
            turnNodes = listOf(
                TurnNodeInfo(host = "custom-unlimited.example.com", label = "My VPS", maxKbps = 0, custom = true),
                TurnNodeInfo(host = "custom-capped.example.com", label = "My 20M", maxKbps = 20_000, custom = true),
                TurnNodeInfo(host = "custom-invalid.example.com", label = "Bad", maxKbps = 500, custom = true),
                TurnNodeInfo(host = "official-legacy.example.com", label = "Official", maxKbps = 0, custom = false),
            ),
        )
        val uncappedCap = turnNodeMaxKbps(creds, "custom-unlimited.example.com")
        assertEquals(DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS, uncappedCap)
        assertEquals(20_000, turnNodeMaxKbps(creds, "custom-capped.example.com"))
        assertEquals(0, turnNodeMaxKbps(creds, "custom-invalid.example.com"))
        assertEquals(0, turnNodeMaxKbps(creds, "official-legacy.example.com"))

        // Uncapped custom node unlocks P2P-grade 4..100 Mbps bitrate slider and SharpText 4:4:4.
        val range = resolveSessionBitrateRange(isTurn = true, relayNodeMaxKbps = uncappedCap)
        assertEquals(4, range.minMbps)
        assertEquals(100, range.maxMbps)
        assertEquals(16, range.autoMbps)
        assertEquals("TURN ≤ 100 Mbps", range.capLabel)
        assertFalse(isSharpTextDisabledForRelay(isTurn = true, relayNodeMaxKbps = uncappedCap))

        // Empty host returns 100_000 across all-uncapped custom nodes, or conservative min with official 3200.
        val customOnly = creds.copy(
            turnNodes = listOf(
                TurnNodeInfo(host = "custom-a.example.com", maxKbps = 0, custom = true),
                TurnNodeInfo(host = "custom-b.example.com", maxKbps = 0, custom = true),
            ),
        )
        assertEquals(DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS, turnNodeMaxKbps(customOnly, ""))

        val merged = creds.copy(
            turnNodes = listOf(
                TurnNodeInfo(host = "custom-a.example.com", maxKbps = 0, custom = true),
                TurnNodeInfo(host = "43.139.148.5", maxKbps = 3_200, custom = false),
            ),
        )
        assertEquals(3_200, turnNodeMaxKbps(merged, ""))
        assertEquals(DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS, resolveActiveTurnMaxKbps(merged, "custom-a.example.com", ""))
    }

    @Test fun resolveSessionBitrateRangeCoversAllTurnBandwidthsAndP2P() {
        data class Case(
            val name: String,
            val isTurn: Boolean,
            val maxKbps: Int,
            val wantMin: Int,
            val wantMax: Int,
            val wantAuto: Int,
            val wantPresets: List<Int>,
            val wantLabel: String?,
            val wantSharpDisabled: Boolean,
        )

        val cases = listOf(
            Case("3M TURN", true, 2400, 1, 2, 2, listOf(1, 2), "TURN ≤ 2.4 Mbps", true),
            Case("4M TURN", true, 3200, 1, 2, 2, listOf(1, 2), "TURN ≤ 3.2 Mbps", true),
            Case("4M legacy TURN default", true, 0, 1, 2, 2, listOf(1, 2), "TURN ≤ 3.2 Mbps", true),
            Case("5M TURN", true, 4000, 1, 3, 3, listOf(1, 2, 3), "TURN ≤ 4 Mbps", true),
            Case("7.5M TURN", true, 6000, 4, 5, 5, listOf(4, 5), "TURN ≤ 6 Mbps", true),
            Case("20M TURN", true, 16000, 4, 16, 14, listOf(4, 8, 16), "TURN ≤ 16 Mbps", false),
            Case("200M TURN", true, 160000, 4, 100, 16, listOf(8, 24, 50, 100), "TURN ≤ 100 Mbps", false),
            Case("1G TURN", true, 800000, 4, 100, 16, listOf(8, 24, 50, 100), "TURN ≤ 100 Mbps", false),
            Case("P2P", false, 0, 4, 100, 16, listOf(8, 24, 50, 100), null, false),
        )

        for (tc in cases) {
            val got = resolveSessionBitrateRange(isTurn = tc.isTurn, relayNodeMaxKbps = tc.maxKbps)
            assertEquals("${tc.name} minMbps", tc.wantMin, got.minMbps)
            assertEquals("${tc.name} maxMbps", tc.wantMax, got.maxMbps)
            assertEquals("${tc.name} autoMbps", tc.wantAuto, got.autoMbps)
            assertEquals("${tc.name} presets", tc.wantPresets, got.presets)
            assertEquals("${tc.name} capLabel", tc.wantLabel, got.capLabel)
            assertEquals(
                "${tc.name} sharpTextDisabled",
                tc.wantSharpDisabled,
                isSharpTextDisabledForRelay(tc.isTurn, tc.maxKbps),
            )
        }
    }

    @Test fun lowBandwidthTurnPreservesP2PPreferenceAndHighBandwidthUnlocks() {
        // 3M TURN node with saved P2P 50M preference:
        val initial3M = resolveSessionBitrateDisplayState(
            isTurn = true,
            relayNodeMaxKbps = 2400,
            p2pBitrateCapMbps = 50,
            relayBitrateCapMbps = 0,
        )
        assertTrue(initial3M.isAuto)
        assertEquals(2, initial3M.selectedMbps)
        assertEquals(0, resolveEffectiveMaxBitrateKbps(true, 2400, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))

        // Manual 1M on 3M TURN stores in relayBitrateCapMbps and does NOT overwrite saved P2P 50M.
        val pick1M = applySessionBitrateSelection(
            requestedMbps = 1,
            isTurn = true,
            relayNodeMaxKbps = 2400,
            currentP2pBitrateCapMbps = 50,
        )
        assertFalse(pick1M.persistP2PPreference)
        assertEquals(50, pick1M.p2pBitrateCapMbps)
        assertEquals(1, pick1M.relayBitrateCapMbps)
        assertEquals(1000, pick1M.effectiveMaxBitrateKbps)

        val manual3M = resolveSessionBitrateDisplayState(
            isTurn = true,
            relayNodeMaxKbps = 2400,
            p2pBitrateCapMbps = pick1M.p2pBitrateCapMbps,
            relayBitrateCapMbps = pick1M.relayBitrateCapMbps,
        )
        assertFalse(manual3M.isAuto)
        assertEquals(1, manual3M.selectedMbps)
        assertEquals(1, manual3M.effectiveCapMbps)

        // Switching back to Auto on 3M TURN still preserves saved P2P 50M.
        val backAuto = applySessionBitrateSelection(
            requestedMbps = 0,
            isTurn = true,
            relayNodeMaxKbps = 2400,
            currentP2pBitrateCapMbps = 50,
        )
        assertFalse(backAuto.persistP2PPreference)
        assertEquals(50, backAuto.p2pBitrateCapMbps)
        assertEquals(0, backAuto.relayBitrateCapMbps)
        assertEquals(0, backAuto.effectiveMaxBitrateKbps)

        // Medium-BW 20M TURN (16 Mbps): clamps outgoing saved 50M to 16000 kbps; user pick persists.
        assertEquals(16000, resolveEffectiveMaxBitrateKbps(true, 16000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))
        val display20M = resolveSessionBitrateDisplayState(true, 16000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0)
        assertFalse(display20M.isAuto)
        assertEquals(16, display20M.selectedMbps)
        val pick8M = applySessionBitrateSelection(8, true, 16000, currentP2pBitrateCapMbps = 50)
        assertTrue(pick8M.persistP2PPreference)
        assertEquals(8, pick8M.p2pBitrateCapMbps)
        assertEquals(8000, pick8M.effectiveMaxBitrateKbps)

        // High-BW 200M TURN (160 Mbps): unlocks full 4..100 Mbps, applies saved 50M, allows 100M.
        assertEquals(50000, resolveEffectiveMaxBitrateKbps(true, 160000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))
        val pick100M = applySessionBitrateSelection(100, true, 160000, currentP2pBitrateCapMbps = 50)
        assertTrue(pick100M.persistP2PPreference)
        assertEquals(100, pick100M.p2pBitrateCapMbps)
        assertEquals(100000, pick100M.effectiveMaxBitrateKbps)

        // Tight-TURN 85% video payload cap (<= 6000 kbps):
        assertEquals(2040, turnVideoPayloadCapKbps(2400))
        assertEquals(2720, turnVideoPayloadCapKbps(3200))
        assertEquals(3400, turnVideoPayloadCapKbps(4000))
        assertEquals(5100, turnVideoPayloadCapKbps(6000))
        assertEquals(6001, turnVideoPayloadCapKbps(6001))
        assertEquals(16000, turnVideoPayloadCapKbps(16000))
        // 4M official TURN (3200 kbps): slider clamps 3 Mbps request to 2 Mbps (2000 kbps),
        // and stale explicit 3 Mbps relay cap clamps outgoing bitrate to 2720 kbps (85%).
        val pick3MOn4M = applySessionBitrateSelection(3, true, 3200, currentP2pBitrateCapMbps = 50)
        assertFalse(pick3MOn4M.persistP2PPreference)
        assertEquals(50, pick3MOn4M.p2pBitrateCapMbps)
        assertEquals(2, pick3MOn4M.relayBitrateCapMbps)
        assertEquals(2000, pick3MOn4M.effectiveMaxBitrateKbps)
        assertEquals(2720, resolveEffectiveMaxBitrateKbps(true, 3200, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 3))
        // 7.5M TURN (6000 kbps): non-low-BW relay clamps saved P2P 50M to 5100 kbps (85% payload headroom).
        assertEquals(5100, resolveEffectiveMaxBitrateKbps(true, 6000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))
    }

    @Test fun probeTurnNodesMeasuresLocalUdpStunAndTcpFallbackInOrder() = runBlocking {
        val slowResponder = startFakeStunResponder(delayMs = 90L)
        val fastResponder = startFakeStunResponder(delayMs = 0L)
        val tcpServer = ServerSocket(0, 8, InetAddress.getByName("127.0.0.1"))
        val tcpAcceptThread = thread(isDaemon = true, name = "test-turn-tcp") {
            while (!tcpServer.isClosed) {
                runCatching { tcpServer.accept().close() }.onFailure { break }
            }
        }

        try {
            val nodes = listOf(
                TurnNodeInfo(
                    host = "slow.turn.test",
                    label = "Slow",
                    urls = listOf("turn:127.0.0.1:${slowResponder.port}?transport=udp"),
                ),
                TurnNodeInfo(
                    host = "fast.turn.test",
                    label = "Fast",
                    urls = listOf("turn:127.0.0.1:${fastResponder.port}?transport=udp"),
                ),
                TurnNodeInfo(
                    host = "tcp.turn.test",
                    label = "TCP",
                    urls = listOf("turn:127.0.0.1:${tcpServer.localPort}?transport=tcp"),
                ),
            )

            val results = probeTurnNodes(nodes, timeoutMs = 1500)
            assertEquals(3, results.size)
            assertEquals("slow.turn.test", results[0].host)
            assertEquals("fast.turn.test", results[1].host)
            assertEquals("tcp.turn.test", results[2].host)

            assertTrue("slow UDP should be reachable", results[0].reachable)
            assertEquals("udp", results[0].transport)
            assertTrue("fast UDP should be reachable", results[1].reachable)
            assertEquals("udp", results[1].transport)
            assertTrue("TCP node should be reachable", results[2].reachable)
            assertEquals("tcp", results[2].transport)
            assertTrue(
                "expected fast RTT (${results[1].rttMs}ms) < slow RTT (${results[0].rttMs}ms)",
                results[1].rttMs < results[0].rttMs,
            )
            assertTrue(results[2].rttMs >= 1)
        } finally {
            slowResponder.close()
            fastResponder.close()
            runCatching { tcpServer.close() }
            tcpAcceptThread.join(500)
        }
    }

    @Test fun probeTurnNodesFallsBackToTcpWhenUdpResponseIsInvalidOrUnavailable() = runBlocking {
        // Bind a UDP socket that replies with invalid (non-STUN) bytes, and a TCP server
        // so probing a node with both UDP and TCP URLs exercises the UDP -> TCP fallback.
        val badUdpSocket = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val badUdpThread = thread(isDaemon = true, name = "test-bad-udp") {
            val buf = ByteArray(256)
            while (!badUdpSocket.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                try {
                    badUdpSocket.receive(pkt)
                } catch (_: Throwable) {
                    break
                }
                val bogus = ByteArray(20) { 0x55 }
                runCatching { badUdpSocket.send(DatagramPacket(bogus, bogus.size, pkt.socketAddress)) }
            }
        }
        val tcpServer = ServerSocket(0, 8, InetAddress.getByName("127.0.0.1"))
        val tcpThread = thread(isDaemon = true, name = "test-fallback-tcp") {
            while (!tcpServer.isClosed) {
                runCatching { tcpServer.accept().close() }.onFailure { break }
            }
        }
        try {
            val nodes = listOf(
                TurnNodeInfo(
                    host = "fallback.turn.test",
                    label = "Fallback",
                    urls = listOf(
                        "turn:127.0.0.1:${badUdpSocket.localPort}?transport=udp",
                        "turn:127.0.0.1:${tcpServer.localPort}?transport=tcp",
                    ),
                ),
            )
            val results = probeTurnNodes(nodes, timeoutMs = 1000)
            assertEquals(1, results.size)
            assertTrue("expected TCP fallback to succeed", results[0].reachable)
            assertEquals("tcp", results[0].transport)
            assertTrue(results[0].rttMs >= 1)
        } finally {
            runCatching { badUdpSocket.close() }
            runCatching { tcpServer.close() }
            badUdpThread.join(500)
            tcpThread.join(500)
        }
    }

    private class FakeStunResponder(
        val port: Int,
        private val socket: DatagramSocket,
        private val worker: Thread,
    ) {
        fun close() {
            runCatching { socket.close() }
            worker.join(500)
        }
    }

    private fun startFakeStunResponder(delayMs: Long): FakeStunResponder {
        val socket = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val worker = thread(isDaemon = true, name = "test-stun-${socket.localPort}") {
            val buf = ByteArray(1500)
            while (!socket.isClosed) {
                val packet = DatagramPacket(buf, buf.size)
                try {
                    socket.receive(packet)
                } catch (_: Throwable) {
                    break
                }
                if (packet.length < 20) continue
                val magic = ((buf[4].toInt() and 0xFF) shl 24) or
                    ((buf[5].toInt() and 0xFF) shl 16) or
                    ((buf[6].toInt() and 0xFF) shl 8) or
                    (buf[7].toInt() and 0xFF)
                if (magic != 0x2112A442) continue
                val resp = ByteArray(20)
                resp[0] = 0x01
                resp[1] = 0x01
                resp[2] = 0x00
                resp[3] = 0x00
                System.arraycopy(buf, 4, resp, 4, 16)
                val targetAddr = packet.socketAddress
                if (delayMs > 0L) {
                    Thread.sleep(delayMs)
                }
                runCatching {
                    socket.send(DatagramPacket(resp, resp.size, targetAddr))
                }
            }
        }
        return FakeStunResponder(socket.localPort, socket, worker)
    }
}
