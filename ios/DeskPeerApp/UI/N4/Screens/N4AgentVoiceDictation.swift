import Foundation
import SwiftUI

#if canImport(Speech) && canImport(AVFoundation)
import AVFoundation
import Speech

@MainActor
final class N4AgentVoiceDictationController: ObservableObject {
    @Published var isRecording: Bool = false
    @Published var errorMessage: String? = nil

    private var recognizer: SFSpeechRecognizer? = SFSpeechRecognizer()
    private var recognitionRequest: SFSpeechAudioBufferRecognitionRequest?
    private var recognitionTask: SFSpeechRecognitionTask?
    private let audioEngine = AVAudioEngine()
    private var prefixText: String = ""

    var isAvailable: Bool {
        recognizer?.isAvailable ?? false
    }

    func toggle(currentText: String, onTextUpdate: @escaping (String) -> Void) {
        if isRecording {
            stop()
            return
        }
        start(currentText: currentText, onTextUpdate: onTextUpdate)
    }

    func stop() {
        if audioEngine.isRunning {
            audioEngine.stop()
            audioEngine.inputNode.removeTap(onBus: 0)
        }
        recognitionRequest?.endAudio()
        recognitionTask?.cancel()
        recognitionRequest = nil
        recognitionTask = nil
        isRecording = false
    }

    private func start(currentText: String, onTextUpdate: @escaping (String) -> Void) {
        errorMessage = nil
        SFSpeechRecognizer.requestAuthorization { [weak self] authStatus in
            Task { @MainActor [weak self] in
                guard let self else { return }
                guard authStatus == .authorized else {
                    self.errorMessage = L10n.t("请在系统设置中允许语音识别权限。")
                    return
                }
                self.beginAudioSession(currentText: currentText, onTextUpdate: onTextUpdate)
            }
        }
    }

    private func beginAudioSession(currentText: String, onTextUpdate: @escaping (String) -> Void) {
        stop()
        guard let recognizer, recognizer.isAvailable else {
            errorMessage = L10n.t("当前设备语音识别不可用。")
            return
        }
        do {
            let audioSession = AVAudioSession.sharedInstance()
            try audioSession.setCategory(.record, mode: .measurement, options: .duckOthers)
            try audioSession.setActive(true, options: .notifyOthersOnDeactivation)

            let req = SFSpeechAudioBufferRecognitionRequest()
            req.shouldReportPartialResults = true
            self.recognitionRequest = req
            self.prefixText = currentText.trimmingCharacters(in: .whitespacesAndNewlines)

            let inputNode = audioEngine.inputNode
            let recordingFormat = inputNode.outputFormat(forBus: 0)
            inputNode.installTap(onBus: 0, bufferSize: 1024, format: recordingFormat) { buffer, _ in
                req.append(buffer)
            }
            audioEngine.prepare()
            try audioEngine.start()
            isRecording = true

            recognitionTask = recognizer.recognitionTask(with: req) { [weak self] result, err in
                Task { @MainActor [weak self] in
                    guard let self else { return }
                    if let result {
                        let spoken = result.bestTranscription.formattedString
                        if self.prefixText.isEmpty {
                            onTextUpdate(spoken)
                        } else if !spoken.isEmpty {
                            onTextUpdate("\(self.prefixText) \(spoken)")
                        }
                        if result.isFinal {
                            self.stop()
                        }
                    } else if let err {
                        self.errorMessage = err.localizedDescription
                        self.stop()
                    }
                }
            }
        } catch {
            errorMessage = error.localizedDescription
            stop()
        }
    }
}
#else
@MainActor
final class N4AgentVoiceDictationController: ObservableObject {
    @Published var isRecording: Bool = false
    @Published var errorMessage: String? = nil

    var isAvailable: Bool { false }

    func toggle(currentText: String, onTextUpdate: @escaping (String) -> Void) {
        errorMessage = L10n.t("当前设备语音识别不可用。")
    }

    func stop() {
        isRecording = false
    }
}
#endif
