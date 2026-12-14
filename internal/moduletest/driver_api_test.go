package moduletest

// allowedPublicDriverType lists the driver types the public API may
// reach. Adding an alias alone does not make a new type public.
func allowedPublicDriverType(name string) bool {
	switch name {
	// Values apps and tests build or read.
	case
		"AccessibilityAction", "AccessibilityPosition", "AccessibilityValue", "Accessible", "Affinity",
		"AgeDeclaration", "AgeRange", "AgeSupervision",
		"AlertAction", "AlertConfig", "AlertRole", "AndroidEventMapper",
		"AndroidPropMapper", "AndroidViewProp", "AnimatedArg", "AnimatedProp",
		"AnimatedPropSetter", "Animation", "AnimationKind",
		"Appearance", "AtlasSprite", "AtlasSprites", "AtlasTransform", "Attester", "AttributedText", "AudioSession", "AutoCapitalize",
		"AutoComplete", "BackdropMaterial", "Battery", "BatteryState", "BlendMode", "BorderStyle",
		"Bounds", "BoxShadow", "CanvasAction", "CanvasGradient", "CanvasNode",
		"Caret", "Channel", "CheckedState", "ClipboardImage", "ClipboardItem", "ClipboardRepresentation", "CodeKind",
		"Color", "ColorMatrix", "ColorScheme", "ColorSpace", "ColorStop", "ColorValue",
		"CompositeOp", "CompositionClause", "CompositionUnderline", "CompressedFormat", "CompressedImage", "CompressedLevel", "Corners", "Cursor", "Curve",
		"CameraDevice", "CameraPreviewError", "CustomCursor", "DecayConfig", "DeferredColor", "Directory", "DisplayInfo",
		"DrawArg", "DrawKind", "DrawOp", "DrawSlot", "DynamicColors", "OffscreenCanvas", "CanvasVertex", "WebSchemeRequest", "WebSchemeResponse", "SharedItem", "DiskSpace", "RuntimeInfo", "FontRuntime", "ImageDecoder", "VideoHeaders", "GPUDeviceLostReason", "WebWindowRequest", "SelectedRange", "WebSchemeHandler", "NowPlaying", "MediaCommand", "MediaCommandKind",
		"Drawing", "EaseMode", "Easing", "EasingKind",
		"EdgeColors", "EdgeEffect", "Edges", "EditAction", "Effects",
		"EllipsizeMode", "Environment", "ExpandedState", "Extrapolate", "File",
		"FillRule", "Filter", "FilterKind", "Font",
		"FontExtent", "FontVariant", "FontWeight", "FrontmostAppInfo",
		"GameAchievement", "GameIdentityProof", "GamePlayer", "GamePlayerScope", "GameScoreEntry",
		"GameServices", "GameTimeScope", "Geometry", "GesturePhase", "GlassEffect", "Gradient",
		"GradientCorner", "GradientExtent", "GradientKind", "GradientPaint",
		"GradientSpread", "GradientStop", "HapticEvent", "HapticPattern", "HeaderSystemItem", "HingeState",
		"HotKeyState", "Idiom", "MiniProgramAPI", "ImageColorSpace", "ImageSampling", "ImageScales", "ImageSource",
		"Interpolation", "KeyboardAppearance", "KeyboardDismissMode", "KeyboardTaps",
		"KeyboardType", "Keyframe", "KeyframeAnimation", "Keyframes", "KeyframeStep",
		"LayoutAnimation", "LayoutCurve", "LayoutProperty", "LayoutTransition",
		"Length", "Lifecycle", "LineCap", "LineDash",
		"LineJoin", "LiveRegion", "LocaleSettings", "LocationFix",
		"LocationOptions", "LowPowerMode", "Matrix3D", "MemoryPressure", "MemorySecrets", "MenuBarMode",
		"MenuIcon", "MenuRole", "ModalAnimation", "ModalPresentation", "Modifiers",
		"MotionOptions", "MotionSample", "MotionSensors", "MouseButton",
		"StepSample", "ActivityKinds", "ActivityConfidence", "ActivitySample",
		"PressureSample", "GeofenceRegion", "GeofenceState", "GeofenceOptions", "GeofenceSample", "BackgroundMotionOptions",
		"NativeComponent", "NativeComponents", "NativeContext", "NativeFactory", "NativeHandle", "NativeHandleKind", "Network",
		"NodeID", "OS", "OSVersion", "ObjectPosition",
		"Obstruction", "OfferPaymentMode", "OfferType", "Opacity", "Orientation", "Outline",
		"Paint", "PaintStyle", "PanActivation", "PasteBehavior",
		"PasteEvent", "PastedFile", "Path", "PathSegment", "PathSegmentKind", "PeriodUnit",
		"PickFormat", "PickedFile", "PictureInPictureState", "Pictures",
		"Point", "Pointer", "PointerEvents", "PointerKind", "Points", "PositionAxis",
		"PreparedText", "Product", "ProductType", "PromotionalOffer",
		"Region", "RenewalState", "ResizeMode", "ReturnKeyType", "Ripple",
		"Role", "SVG", "ScannedCode", "ScreenAnimation",
		"ScrollBehavior", "ScrollEdge", "SecretAccessible", "SecretItem",
		"SecretStore", "Selectable", "SelectionAction", "SensorNumber", "SensorQuaternion",
		"SensorVector", "ShaderNode", "ShaderPaint", "ShaderRole", "SharedFile",
		"Size", "SnapAlignment", "SpringConfig", "StatusBarStyle", "SystemFontFamily",
		"StepPosition", "SubmitBehavior", "Subscription", "SubscriptionOffer", "SystemGestureEdge", "SystemGestureOptions",
		"SubscriptionPeriod", "SubscriptionStatus", "TabBadge", "TextAlign", "TextAttachment", "TextBackground",
		"TextBaseline", "TextDecoration", "TextDecorationStyle", "TextEngine",
		"TextLayout", "TextLine", "TextMetrics", "TextRange", "TextRendering",
		"TextShadow", "TextSpan", "TextStyle", "ThermalState", "TimingConfig",
		"TitleBarStyle", "Touch", "Transaction", "TransactionOffer", "Transform",
		"Transition", "TransitionProperty", "VerticalAlign", "VerticalBarEdge",
		"ViewPaint", "ViewPaintKind", "Voice", "WebCookie",
		"WebCookieFilter", "WebDownload", "WebDownloadState", "WebInput",
		"WebInputFeatures", "WebInputKind", "WebMedia", "WebNavigation", "WebProxy", "WebSameSite", "WebSnapshot", "WebSubresources",
		"WebSource", "WebViewCapabilities", "WindowCapabilities", "WindowConstraints", "WindowControls", "WindowControlsStyle",
		"WindowDrag", "WindowFrame", "WindowLevel", "WindowMaterial",
		"WindowPlacement", "WindowPointerEvents", "WindowWorkspaces":
		return true
	// Protocol types still exported by the existing API. Move callers
	// to app-facing types as these entries are removed (#181).
	case
		"EventKind", "EventMask":
		return true
	}
	return false
}
