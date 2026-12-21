import UIKit
import AVFoundation

/// The camera session exists only while the scanner is visible. AVFoundation
/// returns QR metadata locally and no image or video is retained.
final class QRScanner: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
    var completion: ((String?, String?) -> Void)?
    private let session = AVCaptureSession()
    private let work = DispatchQueue(label: "app.airmic.camera")
    private let border = UIView()
    private let titleLabel = UILabel()
    private let cancel = UIButton(type: .system)
    private var preview: AVCaptureVideoPreviewLayer?
    private var finished = false
    override var preferredStatusBarStyle: UIStatusBarStyle { .lightContent }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        let layer = AVCaptureVideoPreviewLayer(session: session)
        layer.videoGravity = .resizeAspectFill
        preview = layer
        view.layer.addSublayer(layer)

        let mint = UIColor(red: 0.52, green: 0.92, blue: 0.88, alpha: 1)
        border.layer.borderWidth = 2
        border.layer.borderColor = mint.cgColor
        border.layer.cornerRadius = 26
        border.layer.cornerCurve = .continuous
        border.isUserInteractionEnabled = false

        titleLabel.text = "扫描电脑上的声桥二维码"
        titleLabel.font = .systemFont(ofSize: 17, weight: .semibold)
        titleLabel.textColor = .white
        titleLabel.textAlignment = .center
        titleLabel.layer.shadowOpacity = 0.8
        titleLabel.layer.shadowRadius = 8
        titleLabel.layer.shadowOffset = .zero

        cancel.setTitle("取消", for: .normal)
        cancel.setTitleColor(.white, for: .normal)
        cancel.titleLabel?.font = .systemFont(ofSize: 16, weight: .medium)
        cancel.backgroundColor = UIColor.black.withAlphaComponent(0.52)
        cancel.layer.cornerRadius = 24
        cancel.addTarget(self, action: #selector(close), for: .touchUpInside)
        for item in [border, titleLabel, cancel] as [UIView] { view.addSubview(item) }
    }
    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let area = view.safeAreaLayoutGuide.layoutFrame
        let side = min(340, min(area.width * 0.72, area.height * 0.54))
        preview?.frame = view.bounds
        border.frame = CGRect(x: area.midX - side/2, y: area.midY - side/2 - 8, width: side, height: side)
        titleLabel.frame = CGRect(x: area.minX, y: border.frame.minY - 56, width: area.width, height: 38)
        cancel.frame = CGRect(x: area.midX - 53, y: min(area.maxY-56, border.frame.maxY+54), width: 106, height: 48)
        if let c = preview?.connection, c.isVideoOrientationSupported {
            switch view.window?.windowScene?.interfaceOrientation {
            case .landscapeLeft: c.videoOrientation = .landscapeLeft
            case .landscapeRight: c.videoOrientation = .landscapeRight
            case .portraitUpsideDown: c.videoOrientation = .portraitUpsideDown
            default: c.videoOrientation = .portrait
            }
        }
    }
    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        let session = self.session
        work.async { [weak self] in
            guard let self else { return }
            let output = AVCaptureMetadataOutput()
            guard let camera = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: .back),
                  let input = try? AVCaptureDeviceInput(device: camera),
                  session.canAddInput(input), session.canAddOutput(output) else {
                DispatchQueue.main.async { self.finish(nil, "相机不可用，请改用粘贴链接。") }
                return
            }
            session.beginConfiguration()
            session.addInput(input)
            session.addOutput(output)
            output.setMetadataObjectsDelegate(self, queue: .main)
            guard output.availableMetadataObjectTypes.contains(.qr) else {
                session.commitConfiguration()
                DispatchQueue.main.async { self.finish(nil, "设备不支持扫码，请粘贴配对链接。") }
                return
            }
            output.metadataObjectTypes = [.qr]
            session.commitConfiguration()
            session.startRunning()
            DispatchQueue.main.async { self.view.setNeedsLayout() }
        }
    }
    override func viewDidDisappear(_ animated: Bool) {
        super.viewDidDisappear(animated)
        let session = self.session
        work.async { if session.isRunning { session.stopRunning() } }
    }
    @objc private func close() { finish(nil, nil) }
    func metadataOutput(_ output: AVCaptureMetadataOutput, didOutput objects: [AVMetadataObject], from connection: AVCaptureConnection) {
        for case let code as AVMetadataMachineReadableCodeObject in objects {
            if code.type == .qr, let value = code.stringValue {
                finish(value, nil)
                return
            }
        }
    }
    private func finish(_ value: String?, _ message: String?) {
        guard !finished else { return }
        finished = true
        let callback = completion
        completion = nil
        dismiss(animated: true) { callback?(value, message) }
    }
}
