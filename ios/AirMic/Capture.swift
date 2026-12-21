import AVFoundation
import Foundation

/// Owns the input-only graph for one unpaused period. Unlike a tap with a
/// large minimum block size, a sink follows the hardware render cadence.
final class Capture {
    private var engine: AVAudioEngine?
    private var sink: AVAudioSinkNode?
    private var generation: UInt64 = 0
    private let slots = DispatchSemaphore(value: 8)
    var onPacket: ((Data, Float) -> Void)?

    func start(voice: Bool) throws {
        stop()
        #if os(iOS)
        let session = AVAudioSession.sharedInstance()
        try session.setCategory(.playAndRecord, mode: voice ? .voiceChat : .measurement, options: [.allowBluetooth])
        try? session.setPreferredSampleRate(48000)
        try? session.setPreferredIOBufferDuration(0.01)
        try session.setActive(true)
        #endif
        let graph = AVAudioEngine()
        engine = graph
        let input = graph.inputNode
        if voice {
            // Fall back to the OS-selected route on hardware that does
            // not support voice processing, such as some USB interfaces.
            try? input.setVoiceProcessingEnabled(true)
        }
        let format = input.outputFormat(forBus: 0)
        guard format.sampleRate >= 8000, format.sampleRate <= 192000, format.channelCount > 0,
              format.commonFormat == .pcmFormatFloat32 else {
            stop()
            throw BridgeError("当前音频设备不支持拾音，请切换麦克风。")
        }
        let id = generation
        let slots = self.slots
        let encoder = PCMFramer(inputRate: format.sampleRate) { [weak self] data, level in
            guard slots.wait(timeout: .now()) == .success else { return }
            DispatchQueue.main.async { [weak self] in
                defer { slots.signal() }
                guard let self, self.generation == id else { return }
                self.onPacket?(data, level)
            }
        }
        let node = AVAudioSinkNode { _, count, list in
            guard list.pointee.mNumberBuffers > 0 else { return noErr }
            let first = list.pointee.mBuffers
            let channels = max(1, Int(first.mNumberChannels))
            guard let raw = first.mData else { return noErr }
            let frames = min(Int(count), Int(first.mDataByteSize) / (MemoryLayout<Float>.stride * channels))
            encoder.process(raw.assumingMemoryBound(to: Float.self), frames: frames, stride: channels)
            return noErr
        }
        sink = node
        graph.attach(node)
        do {
            #if compiler(>=6.4)
            if #available(iOS 27.0, macOS 27.0, *) {
                try graph.connectNode(input, to: node, format: format)
            } else {
                graph.connect(input, to: node, format: format)
            }
            #else
            graph.connect(input, to: node, format: format)
            #endif
            graph.prepare()
            try graph.start()
        } catch { stop(); throw error }
    }
    func stop() {
        generation &+= 1
        guard let graph = engine else { return }
        graph.stop()
        if let sink { graph.detach(sink) }
        sink = nil
        engine = nil
        #if os(iOS)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        #endif
    }
    deinit { stop() }
}
