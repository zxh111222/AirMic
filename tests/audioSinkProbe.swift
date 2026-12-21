import Foundation
import CoreAudio
import AVFoundation
import Accelerate

// This probe refuses to start unless the default is the named virtual
// device. Run only during the synthetic pilot. No audio files are written.
@main enum CaptureTest {
    static func main() throws {
        guard [2, 3].contains(CommandLine.arguments.count) else { exit(2) }
        let target = CommandLine.arguments[1]
        var device: AudioDeviceID = 0, transport: UInt32 = 0
        var a = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDefaultInputDevice, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
        var n = UInt32(MemoryLayout.size(ofValue: device))
        guard AudioObjectGetPropertyData(AudioObjectID(kAudioObjectSystemObject),&a,0,nil,&n,&device) == 0 else {exit(2)}
        a.mSelector = kAudioDevicePropertyTransportType
        guard AudioObjectGetPropertyData(device,&a,0,nil,&n,&transport) == 0,
              transport == kAudioDeviceTransportTypeVirtual else {exit(2)}
        var uid: CFString?
        n = UInt32(MemoryLayout.size(ofValue: uid))
        a.mSelector = kAudioDevicePropertyDeviceUID
        let status = withUnsafeMutablePointer(to: &uid) { ptr in
            AudioObjectGetPropertyData(device, &a, 0, nil, &n, ptr)
        }
        guard status == 0, uid as String? == target else {exit(2)}
        if CommandLine.arguments.count == 3 {
            try speechProbe(CommandLine.arguments[2])
            return
        }
        let capture = Capture()
        var frames = 0
        var best: Double = 0
        capture.onPacket = { data, level in
            frames += 1
            var re = 0.0, im = 0.0
            data.withUnsafeBytes { buf in
                let samples = buf.bindMemory(to: Int16.self)
                for n in 0..<samples.count {
                    let v = Double(samples[n]) / 32768
                    let phase = 2 * Double.pi * Double(n) * 997 / 48000
                    re += v * cos(phase)
                    im += v * sin(phase)
                }
            }
            best = max(best, 2 * hypot(re, im) / 960)
        }
        try capture.start(voice: false)
        DispatchQueue.main.asyncAfter(deadline: .now() + 3) {
            capture.stop()
            print("AVAudioSinkNode -> PCM packets \(frames), 997 Hz amplitude \(best)")
            exit(frames > 90 && best > 0.03 && best < 0.07 ? 0 : 1)
        }
        RunLoop.main.run()
    }

    // Compare only a known, locally synthesized reference. Both vectors
    // are discarded on exit. Neither the PCM nor any device audio is logged.
    static func speechProbe(_ filename: String) throws {
        let ref = try Data(contentsOf: URL(fileURLWithPath: filename))
        let samples = ref.withUnsafeBytes { $0.bindMemory(to: Int16.self).map {Float($0)/32768} }
        guard samples.count >= 48000, samples.count < 48000*30 else { exit(2) }
        var received = [Float]()
        let capture = Capture()
        capture.onPacket = { data, _ in
            data.withUnsafeBytes { received += $0.bindMemory(to: Int16.self).map {Float($0)/32768} }
        }
        try capture.start(voice: false)
        print("PROBE READY")
        fflush(stdout)
        let waitForTransport: Double = ProcessInfo.processInfo.environment["AIRMIC_CLOUD_UI"] == nil ? 1.4 : 6.0
        DispatchQueue.main.asyncAfter(deadline:.now()+Double(samples.count)/48000+waitForTransport) {
            capture.stop()
            guard received.count > samples.count+240 else {exit(3)}
            func dot(_ x: UnsafePointer<Float>, _ y: UnsafePointer<Float>, _ n: Int) -> Float {
                var sum: Float = 0
                vDSP_dotpr(x,1,y,1,&sum,vDSP_Length(n))
                return sum
            }
            func score(_ x: UnsafePointer<Float>, _ y: UnsafePointer<Float>, _ n: Int) -> Float {
                let scale=sqrt(dot(x,x,n)*dot(y,y,n))
                return scale > 1e-12 ? dot(x,y,n)/scale : 0
            }
            func envelope(_ a: [Float]) -> [Float] {
                a.withUnsafeBufferPointer { raw in
                    (0..<(a.count/240)).map { id in
                        let p=raw.baseAddress!+240*id
                        return sqrt(dot(p,p,240)/240)
                    }
                }
            }
            let x=envelope(samples), y=envelope(received)
            var align=0, high: Float=0
            x.withUnsafeBufferPointer { ref in
                y.withUnsafeBufferPointer { rec in
                    for k in 0...(y.count-x.count) {
                        let value=score(ref.baseAddress!,rec.baseAddress!+k,x.count)
                        if value>high {align=k*240; high=value}
                    }
                }
            }
            let width=4800 // nonoverlapping 100 ms windows
            var scores=[Float]()
            samples.withUnsafeBufferPointer { ref in
                received.withUnsafeBufferPointer { rec in
                    for i in stride(from: 0, through: samples.count-width, by: width) {
                        let p=ref.baseAddress!+i
                        if dot(p,p,width)<0.08 {continue}
                        var best: Float=0
                        let left=max(0,i+align-960)
                        let right=min(received.count-width,i+align+960)
                        for k in left...right {
                            best=max(best,score(p,rec.baseAddress!+k,width))
                        }
                        scores.append(best)
                    }
                }
            }
            guard scores.count>3 else {exit(4)}
            let median=scores.sorted()[scores.count/2]
            print("Envelope similarity \(high), speech windows \(scores.count), median \(median), first \(scores[0]), last \(scores.last!), min \(scores.min()!)")
            exit(high>0.94 && median>0.93 && scores.last!>0.8 ? 0 : 1)
        }
        RunLoop.main.run()
    }
}
