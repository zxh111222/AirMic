// Packages the supplied full-bleed icon into a masked macOS .iconset.
// Usage: swift build-scripts/icon.swift design/airmic.png path/to/AirMic.iconset
import AppKit
let args = CommandLine.arguments
let source = NSImage(contentsOfFile: args[1])!
let output = URL(fileURLWithPath: args[2], isDirectory: true)
try FileManager.default.createDirectory(at: output, withIntermediateDirectories: true)
for base in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let size = base * scale
        let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        let context = NSGraphicsContext(bitmapImageRep: rep)!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = context
        context.imageInterpolation = .high
        let cg = context.cgContext
        cg.scaleBy(x: CGFloat(size) / 1024, y: CGFloat(size) / 1024)
        let side: CGFloat = size <= 32 ? 916 : 836
        let box = NSRect(x: (1024-side)/2, y: (1024-side)/2, width: side, height: side)
        let path = NSBezierPath(roundedRect: box, xRadius: side*0.222, yRadius: side*0.222)
        cg.saveGState()
        cg.setShadow(offset: CGSize(width: 0, height: -12), blur: 21, color: NSColor.black.withAlphaComponent(0.32).cgColor)
        NSColor.black.setFill()
        path.fill()
        cg.restoreGState()
        path.addClip()
        source.draw(in: box, from: .zero, operation: .sourceOver, fraction: 1)
        NSColor.white.withAlphaComponent(0.22).setStroke()
        path.lineWidth = 4
        path.stroke()
        NSGraphicsContext.restoreGraphicsState()
        let filename = "icon_\(base)x\(base)" + (scale == 2 ? "@2x" : "") + ".png"
        try rep.representation(using: .png, properties: [:])!.write(to: output.appendingPathComponent(filename))
    }
}
