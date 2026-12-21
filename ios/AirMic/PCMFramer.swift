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

/// Stateful, band-limited 3:1 conversion. Same Q15 taps as src/speech.go.
final class Speech16 {
    private static let taps: [Int] = [0,0,0,1,1,0,-2,-5,-4,2,11,14,5,-14,-29,-24,5,43,57,26,-40,-94,-86,0,114,166,93,-81,-238,-240,-40,249,410,273,-130,-537,-608,-190,513,1002,797,-171,-1378,-1899,-933,1649,5087,8023,9172]
    private var window = [Int](repeating: 0, count: 96 + 960)

    func reset() { window = [Int](repeating: 0, count: 96 + 960) }

    func convert(_ packet: Data) -> Data {
        precondition(packet.count == 1920)
        packet.withUnsafeBytes { bytes in
            for i in 0..<960 {
                let raw = bytes.loadUnaligned(fromByteOffset: 2*i, as: Int16.self)
                window[i+96] = Int(Int16(littleEndian: raw))
            }
        }
        var samples = [Int16](repeating: 0, count: 320)
        for i in 0..<320 {
            let start = 3*i
            var sum = Self.taps[48]*window[start+48]
            for j in 0..<48 {
                sum += Self.taps[j] * (window[start+j]+window[start+96-j])
            }
            samples[i] = Int16(clamping: (sum+16384) >> 15).littleEndian
        }
        for i in 0..<96 { window[i] = window[960+i] }
        return samples.withUnsafeBytes { Data($0) }
    }
}
