#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

@interface Studio : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *web;
@property(strong) NSURL *home;
@property(strong) id activity;
@end

@implementation Studio
- (void)finish {
	[NSApp stop:nil];
	[NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0
		timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:YES];
}
- (void)windowWillClose:(NSNotification *)n { [self finish]; }
- (void)webViewDidClose:(WKWebView *)w { [self.window close]; }
// Выход через main(): прибор получает STOP, запись закрывается.
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)a {
	[self.window close];
	return NSTerminateCancel;
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)a hasVisibleWindows:(BOOL)v {
	[self.window makeKeyAndOrderFront:nil];
	return YES;
}
- (void)webView:(WKWebView *)w decidePolicyForNavigationAction:(WKNavigationAction *)a
	decisionHandler:(void (^)(WKNavigationActionPolicy))done {
	if (a.shouldPerformDownload) return done(WKNavigationActionPolicyDownload);
	NSURL *u = a.request.URL;
	BOOL own = [u.host isEqual:self.home.host] && [u.port isEqual:self.home.port];
	done(own ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)w navigationAction:(WKNavigationAction *)a didBecomeDownload:(WKDownload *)d { d.delegate = self; }
- (void)download:(WKDownload *)d decideDestinationUsingResponse:(NSURLResponse *)r suggestedFilename:(NSString *)name
	completionHandler:(void (^)(NSURL *))done {
	NSSavePanel *p = [NSSavePanel savePanel];
	p.nameFieldStringValue = name;
	[p beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse k) {
		if (k == NSModalResponseOK) [NSFileManager.defaultManager removeItemAtURL:p.URL error:nil];
		done(k == NSModalResponseOK ? p.URL : nil);
	}];
}
- (void)download:(WKDownload *)d didFailWithError:(NSError *)e resumeData:(NSData *)r {
	if (e.code != NSURLErrorCancelled) [NSApp presentError:e];
}
- (void)webView:(WKWebView *)w runOpenPanelWithParameters:(WKOpenPanelParameters *)o initiatedByFrame:(WKFrameInfo *)f
	completionHandler:(void (^)(NSArray<NSURL *> *))done {
	NSOpenPanel *p = [NSOpenPanel openPanel];
	[p beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse k) { done(k == NSModalResponseOK ? p.URLs : nil); }];
}
- (void)webView:(WKWebView *)w runJavaScriptConfirmPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f
	completionHandler:(void (^)(BOOL))done {
	NSAlert *a = [NSAlert new];
	a.messageText = m;
	[a addButtonWithTitle:@"Да"];
	[a addButtonWithTitle:@"Отмена"];
	[a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse k) { done(k == NSAlertFirstButtonReturn); }];
}
@end

static NSMenuItem *submenu(NSMenu *bar, NSString *title) {
	NSMenuItem *i = [bar addItemWithTitle:title action:nil keyEquivalent:@""];
	i.submenu = [[NSMenu alloc] initWithTitle:title];
	return i;
}

void runWindow(const char *url) {
	@autoreleasepool {
		NSApplication *app = NSApplication.sharedApplication;
		app.activationPolicy = NSApplicationActivationPolicyRegular;
		Studio *s = [Studio new];
		app.delegate = s;
		s.home = [NSURL URLWithString:@(url)];
		// Без этого App Nap тормозит приём и запись в свёрнутом окне.
		s.activity = [NSProcessInfo.processInfo beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep reason:@"USB"];

		NSMenu *bar = [NSMenu new];
		NSMenu *m = submenu(bar, @"DSO-510 Studio").submenu;
		[m addItemWithTitle:@"Скрыть" action:@selector(hide:) keyEquivalent:@"h"];
		[m addItemWithTitle:@"Завершить DSO-510 Studio" action:@selector(terminate:) keyEquivalent:@"q"];
		m = submenu(bar, @"Правка").submenu;
		[m addItemWithTitle:@"Вырезать" action:@selector(cut:) keyEquivalent:@"x"];
		[m addItemWithTitle:@"Скопировать" action:@selector(copy:) keyEquivalent:@"c"];
		[m addItemWithTitle:@"Вставить" action:@selector(paste:) keyEquivalent:@"v"];
		[m addItemWithTitle:@"Выбрать всё" action:@selector(selectAll:) keyEquivalent:@"a"];
		m = submenu(bar, @"Окно").submenu;
		[m addItemWithTitle:@"Свернуть" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
		[m addItemWithTitle:@"Закрыть" action:@selector(performClose:) keyEquivalent:@"w"];
		app.mainMenu = bar;

		WKWebViewConfiguration *c = [WKWebViewConfiguration new];
		c.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
		s.web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 1440, 900) configuration:c];
		s.web.navigationDelegate = s;
		s.web.UIDelegate = s;
		s.window = [[NSWindow alloc] initWithContentRect:s.web.frame
			styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
			backing:NSBackingStoreBuffered defer:NO];
		s.window.releasedWhenClosed = NO;
		s.window.title = @"DSO-510 Studio";
		s.window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
		s.window.contentMinSize = NSMakeSize(900, 640);
		s.window.contentView = s.web;
		s.window.delegate = s;
		[s.window center];
		[s.window setFrameAutosaveName:@"main"];
		[s.web loadRequest:[NSURLRequest requestWithURL:s.home]];
		[s.window makeKeyAndOrderFront:nil];
		[s.window makeFirstResponder:s.web];
		[app activateIgnoringOtherApps:YES];
		[app run];
		app.delegate = nil;
	}
}
