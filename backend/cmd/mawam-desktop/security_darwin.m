//go:build darwin && cgo && !ios && !server

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

static NSString *mawamTrustedOrigin = nil;
static int mawamPolicyInstalled = 0;

static BOOL mawamOriginMatches(NSURL *url) {
    if (url == nil || mawamTrustedOrigin == nil) return NO;
    NSString *scheme = [url.scheme lowercaseString];
    NSString *host = [url.host lowercaseString];
    if (scheme.length == 0 || host.length == 0) return NO;
    NSString *origin = nil;
    NSNumber *port = url.port;
    if (port != nil) {
        origin = [NSString stringWithFormat:@"%@://%@:%@", scheme, host, port];
    } else {
        origin = [NSString stringWithFormat:@"%@://%@", scheme, host];
    }
    return [origin isEqualToString:mawamTrustedOrigin];
}

static BOOL mawamSubframeAllowed(NSURL *url) {
    if (mawamOriginMatches(url)) return YES;
    NSString *scheme = [url.scheme lowercaseString];
    if ([scheme isEqualToString:@"data"] || [scheme isEqualToString:@"blob"]) return YES;
    if ([scheme isEqualToString:@"about"]) {
        NSString *absolute = url.absoluteString;
        return [absolute isEqualToString:@"about:blank"] || [absolute hasPrefix:@"about:srcdoc"];
    }
    return NO;
}

static void mawamDecidePolicyAction(id self, SEL _cmd, WKWebView *webView, WKNavigationAction *action, void (^decisionHandler)(WKNavigationActionPolicy)) {
    if (decisionHandler == nil) return;
    NSURL *url = action.request.URL;
    if (action.targetFrame == nil) {
        decisionHandler(WKNavigationActionPolicyCancel);
        return;
    }
    if (action.targetFrame.isMainFrame) {
        decisionHandler(mawamOriginMatches(url) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
        return;
    }
    decisionHandler(mawamSubframeAllowed(url) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

static void mawamDecidePolicyResponse(id self, SEL _cmd, WKWebView *webView, WKNavigationResponse *response, void (^decisionHandler)(WKNavigationResponsePolicy)) {
    if (decisionHandler == nil) return;
    if ([response isForMainFrame]) {
        decisionHandler(mawamOriginMatches(response.response.URL) ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyCancel);
        return;
    }
    decisionHandler(WKNavigationResponsePolicyAllow);
}

static id mawamCreateWebView(id self, SEL _cmd, WKWebView *webView, WKWebViewConfiguration *configuration, WKNavigationAction *navigationAction, WKWindowFeatures *windowFeatures) {
    return nil;
}

static WKWebView *mawamFindWebView(NSView *view) {
    if (view == nil) return nil;
    if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
    for (NSView *child in view.subviews) {
        WKWebView *found = mawamFindWebView(child);
        if (found != nil) return found;
    }
    return nil;
}

static void mawamInstallPolicyMethods(id delegate) {
    if (delegate == nil) return;
    Class cls = [delegate class];
    if (cls == nil) return;
    class_replaceMethod(cls, @selector(webView:decidePolicyForNavigationAction:decisionHandler:), (IMP)mawamDecidePolicyAction, "v@:@@@?");
    class_replaceMethod(cls, @selector(webView:decidePolicyForNavigationResponse:decisionHandler:), (IMP)mawamDecidePolicyResponse, "v@:@@@?");
    class_replaceMethod(cls, @selector(webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:), (IMP)mawamCreateWebView, "@@:@@@@");
}

int mawamInstallPolicy(void *nsWindow, const char *originC) {
    if (nsWindow == NULL || originC == NULL) return 0;
    NSWindow *window = (NSWindow *)nsWindow;
    WKWebView *webView = mawamFindWebView(window.contentView);
    if (webView == nil || webView.navigationDelegate == nil || webView.UIDelegate == nil) return 0;
    NSString *origin = [NSString stringWithUTF8String:originC];
    if (origin == nil) return 0;
    @synchronized([NSAppleEventManager class]) {
        if (mawamTrustedOrigin != origin) {
            [mawamTrustedOrigin release];
            mawamTrustedOrigin = [origin copy];
        }
        mawamPolicyInstalled = 1;
    }
    id<WKNavigationDelegate> navDelegate = [webView.navigationDelegate retain];
    id<WKUIDelegate> uiDelegate = [webView.UIDelegate retain];
    mawamInstallPolicyMethods(navDelegate);
    mawamInstallPolicyMethods(uiDelegate);
    // Re-assign delegates so WKWebView refreshes cached respondsToSelector: flags.
    webView.navigationDelegate = nil;
    webView.navigationDelegate = navDelegate;
    webView.UIDelegate = nil;
    webView.UIDelegate = uiDelegate;
    [navDelegate release];
    [uiDelegate release];
    return 1;
}

int mawamPolicyReady(void) {
    return mawamPolicyInstalled;
}

int mawamPolicyReadyForOrigin(const char *originC) {
    if (originC == NULL) return 0;
    NSString *origin = [NSString stringWithUTF8String:originC];
    if (origin == nil) return 0;
    @synchronized([NSAppleEventManager class]) {
        return mawamPolicyInstalled == 1 && mawamTrustedOrigin != nil && [mawamTrustedOrigin isEqualToString:origin];
    }
}

void mawamInjectBridgeIfTrusted(void *nsWindow, const char *bridgeJsC) {
    if (nsWindow == NULL || bridgeJsC == NULL) return;
    NSWindow *window = (NSWindow *)nsWindow;
    WKWebView *webView = mawamFindWebView(window.contentView);
    if (webView == nil) return;
    NSString *script = [[NSString stringWithUTF8String:bridgeJsC] retain];
    if (script == nil) return;
    [webView evaluateJavaScript:@"location.origin" completionHandler:^(id result, NSError *error) {
        NSString *origin = [result isKindOfClass:[NSString class]] ? (NSString *)result : nil;
        BOOL trusted = NO;
        @synchronized([NSAppleEventManager class]) {
            trusted = origin != nil && mawamTrustedOrigin != nil && [origin isEqualToString:mawamTrustedOrigin];
        }
        if (trusted && error == nil) {
            [webView evaluateJavaScript:script completionHandler:nil];
        }
        [script release];
    }];
}
