import Foundation

/// Stateful, mono float -> 20 ms blocks of little-endian PCM. Keeping an
/// integer phase prevents slow drift for 44.1, 16 and 48 kHz hardware.
final class PCMFramer {
    typealias Sink = (Data, Float) -> Void
    private let rate: Int
    private let sink: Sink
    private var phase = 0
    private var previous: Float?
    private var samples = [Int16](repeating: 0, count: 960)
    private var index = 0
    private var peak: Float = 0

    init(inputRate: Double, output: @escaping Sink) {
        rate = max(1, Int(inputRate.rounded()))
        sink = output
    }
    private func append(_ input: Float) {
        let x = input.isFinite ? max(-1, min(1, input)) : 0
        peak = max(peak, abs(x))
        samples[index] = Int16((x * (x < 0 ? 32768 : 32767)).rounded()).littleEndian
        index += 1
        if index == samples.count {
            let data = samples.withUnsafeBytes { Data($0) }
            sink(data, peak)
            index = 0
            peak = 0
        }
    }
    // Pass the first channel. The input node usually provides mono
    // non-interleaved floats. Stride also handles interleaved inputs.
    func process(_ input: UnsafePointer<Float>, frames: Int, stride: Int = 1) {
        for n in 0..<frames {
            let x = input[n * stride]
            if rate == 48000 {
                append(x)
                continue
            }
            if let old = previous {
                while phase < 48000 {
                    append(old + (x - old) * Float(phase) / 48000)
                    phase += rate
                }
                phase -= 48000
            }
            previous = x
        }
    }
}
