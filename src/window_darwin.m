#import "bridge_darwin.h"
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <IOKit/pwr_mgt/IOPMLib.h>

@interface AirWindow:NSObject<NSApplicationDelegate,NSWindowDelegate,WKUIDelegate,WKNavigationDelegate,WKScriptMessageHandler>
@property(nonatomic,retain) NSWindow *window;
@property(nonatomic,retain) WKWebView *web;
@property(nonatomic,retain) NSURL *url;
@property(nonatomic,retain) NSStatusItem *item;
@property(nonatomic,retain) NSMenuItem *statusLabel;
@property(nonatomic,retain) NSMenuItem *muteButton;
@property(nonatomic,retain) NSMenuItem *disconnectButton;
@property(nonatomic,assign) int state;
@end
static AirWindow *controller;
static NSMenuItem *entry(NSMenu *menu,NSString *name,SEL action,NSString *key,id target){
    NSMenuItem *item=[menu addItemWithTitle:name action:action keyEquivalent:key];
    item.target=target;return item;
}
@implementation AirWindow
- (void)applicationDidFinishLaunching:(NSNotification *)note{
    [NSApp setAppearance:[NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]];
    NSMenu *main=[[[NSMenu alloc] init] autorelease];
    NSMenu *app=[[[NSMenu alloc] initWithTitle:@"声桥"] autorelease];
    [main addItemWithTitle:@"声桥" action:nil keyEquivalent:@""].submenu=app;
    entry(app,@"关于声桥",@selector(orderFrontStandardAboutPanel:),@"",NSApp);
    [app addItem:[NSMenuItem separatorItem]];
    entry(app,@"隐藏声桥",@selector(hide:),@"h",NSApp);
    entry(app,@"退出声桥",@selector(terminate:),@"q",NSApp);
    NSMenu *edit=[[[NSMenu alloc] initWithTitle:@"编辑"] autorelease];
    [main addItemWithTitle:@"编辑" action:nil keyEquivalent:@""].submenu=edit;
    entry(edit,@"撤销",@selector(undo:),@"z",nil);
    entry(edit,@"重做",@selector(redo:),@"Z",nil);
    [edit addItem:[NSMenuItem separatorItem]];
    entry(edit,@"剪切",@selector(cut:),@"x",nil);
    entry(edit,@"拷贝",@selector(copy:),@"c",nil);
    entry(edit,@"粘贴",@selector(paste:),@"v",nil);
    entry(edit,@"全选",@selector(selectAll:),@"a",nil);
    NSMenu *win=[[[NSMenu alloc] initWithTitle:@"窗口"] autorelease];
    [main addItemWithTitle:@"窗口" action:nil keyEquivalent:@""].submenu=win;
    entry(win,@"显示主窗口",@selector(showWindow:),@"0",self);
    entry(win,@"最小化",@selector(performMiniaturize:),@"m",nil);
    entry(win,@"关闭窗口",@selector(performClose:),@"w",nil);
    [NSApp setMainMenu:main];
    self.item=[[NSStatusBar systemStatusBar]statusItemWithLength:NSVariableStatusItemLength];
    self.item.button.toolTip=@"声桥 AirMic";
    NSMenu *bar=[[[NSMenu alloc]initWithTitle:@"声桥"]autorelease];
    self.statusLabel=entry(bar,@"声桥 · 等待连接",nil,@"",nil);
    [bar addItem:[NSMenuItem separatorItem]];
    entry(bar,@"显示声桥",@selector(showWindow:),@"",self);
    self.muteButton=entry(bar,@"切换静音",@selector(mute:),@"",self);
    self.disconnectButton=entry(bar,@"断开麦克风",@selector(disconnect:),@"",self);
    [bar addItem:[NSMenuItem separatorItem]];
    entry(bar,@"退出声桥",@selector(terminate:),@"q",NSApp);
    self.item.menu=bar;
    [self updateStatus:0];
    NSRect visible=NSScreen.mainScreen.visibleFrame;
    NSRect frame=NSMakeRect(0,0,MIN(842,visible.size.width-40),MIN(526,visible.size.height-65));
    self.window=[[[NSWindow alloc]initWithContentRect:frame styleMask:
        NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskResizable|NSWindowStyleMaskMiniaturizable
        backing:NSBackingStoreBuffered defer:NO]autorelease];
    self.window.releasedWhenClosed=NO;
    self.window.title=@"声桥 AirMic";
    self.window.titlebarAppearsTransparent=YES;
    self.window.backgroundColor=[NSColor colorWithSRGBRed:0.039 green:0.067 blue:0.094 alpha:1];
    self.window.contentMinSize=NSMakeSize(716,466);
    self.window.delegate=self;
    WKWebViewConfiguration *cfg=[[[WKWebViewConfiguration alloc]init] autorelease];
    cfg.websiteDataStore=[WKWebsiteDataStore nonPersistentDataStore];
    cfg.preferences.javaScriptCanOpenWindowsAutomatically=NO;
    [cfg.userContentController addScriptMessageHandler:self name:@"airmicCopy"];
    self.web=[[[WKWebView alloc]initWithFrame:frame configuration:cfg]autorelease];
    self.web.navigationDelegate=self;self.web.UIDelegate=self;
    self.web.allowsBackForwardNavigationGestures=NO;
    self.web.underPageBackgroundColor=self.window.backgroundColor;
    self.window.contentView=self.web;
    [self.window center];
    [self showWindow:nil];
    [self.web loadRequest:[NSURLRequest requestWithURL:self.url]];
}
- (void)updateStatus:(int)value{
    self.state=value;
    NSString *name=@[@"waveform",@"waveform.circle.fill",@"mic.slash.fill",@"pause.circle",@"sun.max"][value];
    self.item.button.image=[NSImage imageWithSystemSymbolName:name accessibilityDescription:@"声桥"];
    self.item.button.contentTintColor=value==1?[NSColor systemMintColor]:nil;
    self.statusLabel.title=@[@"声桥 · 等待连接",@"声桥 · 正在传输",@"声桥 · 已静音",@"声桥 · 已暂停接收",@"声桥 · 保持唤醒"][value];
    self.muteButton.hidden=self.disconnectButton.hidden=(value!=1&&value!=2);
}
- (void)showWindow:(id)sender {
    [NSApp activateIgnoringOtherApps:YES];
    [self.window deminiaturize:nil];[self.window makeKeyAndOrderFront:nil];
}
- (void)mute:(id)sender{[self.web evaluateJavaScript:@"window.airmicAction('mute')" completionHandler:nil];}
- (void)disconnect:(id)sender{[self.web evaluateJavaScript:@"window.airmicAction('disconnect')" completionHandler:nil];}
- (BOOL)applicationShouldHandleReopen:(NSApplication*)app hasVisibleWindows:(BOOL)visible {
    [self showWindow:nil];return YES;
}
- (BOOL)windowShouldClose:(NSWindow*)win{
    if(self.state==1||self.state==2||self.state==4){[win orderOut:nil];return NO;}
    [NSApp stop:nil];return YES;
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication*)app {
    [app stop:nil];return NSTerminateCancel;
}
- (BOOL)ours:(NSURL *)url{
    return [url.scheme isEqualToString:@"http"] && [url.host isEqualToString:@"127.0.0.1"] && [self.url.port isEqualToNumber:url.port];
}
- (void)webView:(WKWebView*)web decidePolicyForNavigationAction:(WKNavigationAction*)action decisionHandler:(void (^)(WKNavigationActionPolicy))decide{
    decide([self ours:action.request.URL]&&action.targetFrame.mainFrame?WKNavigationActionPolicyAllow:WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView*)web requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)origin initiatedByFrame:(WKFrameInfo *)frame type:(WKMediaCaptureType)type decisionHandler:(void (^)(WKPermissionDecision))decide{
    const BOOL valid=[origin.host isEqualToString:@"127.0.0.1"] && origin.port==self.url.port.integerValue &&
        type==WKMediaCaptureTypeMicrophone && frame.mainFrame && [self ours:web.URL];
    decide(valid?WKPermissionDecisionPrompt:WKPermissionDecisionDeny);
}
- (void)userContentController:(WKUserContentController*)user didReceiveScriptMessage:(WKScriptMessage*)msg{
    if(msg.frameInfo.mainFrame && [self ours:msg.webView.URL] && [msg.body isKindOfClass:NSString.class] && [msg.body length]<=2048){
        [[NSPasteboard generalPasteboard]clearContents];
        [[NSPasteboard generalPasteboard]setString:msg.body forType:NSPasteboardTypeString];
    }
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView*)web{
    [web loadRequest:[NSURLRequest requestWithURL:self.url]];
}
#if AIRMIC_UI_TEST
// Only built into an ephemeral, local QA bundle. Use WebKit's own surface
// so tests never take a screenshot of another window or the user's screen.
- (void)webView:(WKWebView*)web didFinishNavigation:(WKNavigation*)n {
    NSString *path=NSProcessInfo.processInfo.environment[@"AIRMIC_TEST_IMAGE"];
    if (!path.length) return;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,1600*NSEC_PER_MSEC),dispatch_get_main_queue(),^{
        [web evaluateJavaScript:@"[document.getElementById('headline').textContent, !!document.getElementById('qrImage').naturalWidth,document.getElementById('deviceName').textContent]"
              completionHandler:^(id result,NSError *err){
            NSLog(@"AirMic UI %@ %@",result,err);
            [web takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *img,NSError *error){
                NSData *data=[[[NSBitmapImageRep alloc]initWithData:img.TIFFRepresentation]representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
                [data writeToFile:path atomically:YES];
                am_quit();
            }];
        }];
    });
}
#endif
@end

int am_window(const char *url) { @autoreleasepool {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    controller=[AirWindow new];controller.url=[NSURL URLWithString:@(url)];
    NSApp.delegate=controller;
    [NSApp run];
    return 0;
}}
void am_quit(void){
    dispatch_async(dispatch_get_main_queue(),^{
        [NSApp stop:nil];
        // -stop: takes effect only after the current event has finished.
        // SIGTERM and WebKit callbacks may arrive while waiting for one.
        [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined
            location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0
            context:nil subtype:0 data1:0 data2:0] atStart:YES];
    });
}
void am_set_status(int state){dispatch_async(dispatch_get_main_queue(),^{[controller updateStatus:state];});}
uint32_t am_keep_awake(void){
    IOPMAssertionID identifier=kIOPMNullAssertionID;
    IOReturn status=IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleSystemSleep,
        kIOPMAssertionLevelOn,CFSTR("AirMic - Waiting for microphone"),&identifier);
    return status==kIOReturnSuccess?identifier:0;
}
void am_release_awake(uint32_t identifier){IOPMAssertionRelease(identifier);}
void am_error(const char *msg) { @autoreleasepool {
    [NSApplication sharedApplication];
    NSAlert *alert=[NSAlert new];alert.messageText=@"声桥无法启动";alert.informativeText=@(msg);[alert runModal];[alert release];
}}
