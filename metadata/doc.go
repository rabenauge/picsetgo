// Package metadata reads, edits and transfers image metadata without decoding
// pixels. It provides the shared model and registry using only the Go standard
// library. Each format adapter understands its own container.
//
// [Diff] compares normalized metadata from two reads, including frame fields,
// playback and ICC profile fingerprints. Its values can include personal data.
//
// [github.com/rabenauge/picsetgo/metadata/xmp] exchanges global XMP
// sidecars and plans imports with explicit conflict handling.
//
// [ExportJSON] saves normalized fields, including personal data, without
// native blocks or ICC bytes. [ImportJSON] returns a patch that replaces
// only supplied fields. Use [WalkFiles] to process directory trees.
//
// # Choosing adapters
//
// For content detection and the adapters included in the build, import
// [github.com/rabenauge/picsetgo/metadata/all] and call all.NewRegistry.
// File methods accept an empty format key to request detection.
//
//	registry, err := all.NewRegistry()
//	if err != nil {
//		return err
//	}
//	m, err := registry.ReadFile(ctx, "", "photo.jpg")
//	if err != nil {
//		return err
//	}
//	fmt.Println(m.Format, m.Width, m.Height, m.Fields[metadata.Title])
//
// For a smaller dependency set, register individual adapters with a zero-value
// [Registry]. For example, importing [github.com/rabenauge/picsetgo/metadata/png]
// lets you call registry.Register(png.Adapter{}). Use [NewRegistry] to supply
// your own file detector. Stream methods always take an explicit format key.
// [Registry.Formats] lists the keys available in the current registry.
// A key selects a container reader. For example, "iff" covers ILBM, ACBM,
// PBM, RGB8, RGBN, DEEP and ANIM. [Metadata.Variant] identifies the specific layout when known.
// Use [Registry.Capabilities] to check individual field operations, profile
// writing and privacy cleanup independently. An adapter can support a field
// on only some variants of a format.
//
// # Reading an image
//
// The Fields map in [Metadata] holds ordered lists of UTF-8 strings.
// An absent key and a present empty string have different meanings. [Metadata]
// also reports image dimensions, frame or page information, original [NativeBlock]
// payloads and warnings. Native blocks may include private data and are
// base64-encoded by encoding/json.
//
// [Metadata.SourcesFor] returns the decoded declarations of a field in
// priority order. Selected identifies the source used in Fields. Conflicts
// lists fields whose declarations differ. Check FrameSources and FrameConflicts
// for frame-local text. Opaque packets remain available in Native.
//
//	for _, f := range m.Conflicts {
//		for _, s := range m.SourcesFor(f) {
//			fmt.Println(f, s.Standard, s.Name, s.Values, s.Selected)
//		}
//	}
//
// The optional groups in [Metadata] provide typed views. [Custom] stores
// repeated name=value pairs in PicSetGo XMP. [DescriptiveMetadata] groups
// their values by name.
// [CameraMetadata] reports EXIF exposure compensation in EV, subject distance
// in meters and declared RAW sensor dimensions in pixels. [LocationMetadata]
// groups place names. GPS coordinates use signed decimal degrees.
//
// [TechnicalMetadata] describes sample depths, compression and transparency
// when known. DPI is in pixels per inch. Pixel aspect ratio is the physical
// pixel width divided by its height. A nil boolean means unknown. A non-nil
// false is an explicit result. Check [Capabilities.Fields] before editing.
// An orientation change leaves the stored pixels intact.
//
// # Pages and embedded previews
//
// DCX, MPO, TIFF and JPEG XR adapters select a page with Page. OpenEXR uses Part.
// The default is the first page or part. Register a configured adapter in
// a separate registry to select another one. [Metadata.PageIndex] is
// zero-based and [Metadata.PageCount] gives the total when available.
// Where supported, privacy cleanup covers the entire document.
//
// [Metadata.Document] describes the canvas, pages and layer hierarchy.
// [SelectPreview] ranks stored thumbnails, previews, icons and mip levels.
// Native palette and screen edits in [github.com/rabenauge/picsetgo/metadata/iff]
// and [github.com/rabenauge/picsetgo/metadata/retro] can change displayed colors.
// A nil [PreviewInfo.Valid] means pixel decoding has not been verified.
//
// For camera RAW, [Metadata.Previews] lists embedded images. [PreviewInfo]
// reports dimensions, orientation and a byte range when available. Sensor
// dimensions can differ from every preview. A recognized file can supply
// metadata even if there is no usable preview.
//
// # Color management
//
// [ColorMetadata] reports color declarations and the embedded profile.
// Check [Capabilities.CanWriteICC] before using [Registry.SetICCProfile]
// or [Registry.RemoveICCProfile]. These operations leave pixel values intact.
// [ValidateICCProfile] checks the profile structure and, when known, the
// image color model. [MaxICCSize] bounds the profile size. The file methods
// stage edits before replacing a destination. Removing a declaration does
// not guarantee erasure of old bytes from the container.
//
// # Dynamic range
//
// [HDRMetadata] reports sample type separately from HDR signaling. A nil
// IsHDR means that the header does not establish dynamic range. Inspect
// [MasteringDisplay] separately from the image encoding in [ColorMetadata].
// Light levels are in cd/m². These declarations are read-only.
//
// # Animation timing
//
// [AnimationMetadata] describes one traversal in milliseconds and retains
// exact frame durations as ticks and a time base. Use [FrameDuration] for
// all steps or set [Change.Frame] to address a single zero-based step.
// [LoopCount] counts complete plays, with zero meaning infinite playback.
// GIF, APNG and animated WebP support both edits. IFF ANIM and Windows ANI
// support duration edits. [ParseFrameDuration] accepts integer milliseconds
// or a duration such as "1/60s" and rejects values that require rounding.
// A missing loop count and an explicit zero have different meanings.
//
// # Gaming and GPU textures
//
// [TextureMetadata] reports the first image's layout and native pixel format.
// Mipmap levels include the base image. Check IsArray separately from Type
// for cubemap arrays. Some formats only indicate whether mipmaps exist.
// Inspect the original file for native flags, sampler settings, palettes
// and key/value records. Texture inspection does not validate image data.
//
// # Retro graphics
//
// [Metadata.Retro] is an optional, read-only [RetroMetadata] description.
// The IFF adapter fills it from the image or initial ANIM bitmap without
// decoding pixels. [Metadata.Hardware] and [Metadata.DecoderFields] continue
// to carry decoder-specific information.
// [ColorRegister] preserves a native register number and value. Palette
// holds colors in index order. [Metadata.WithDetails] uses the palette
// length when no palette size was reported. [ColorCycle] describes palette
// rotation separately from animation frames. [ScanlinePalette] describes
// color changes by raster line. Check Warnings for optional data that
// could not be interpreted.
//
//	picture, err := registry.ReadFile(ctx, "iff", "picture.iff")
//	if err != nil {
//		return err
//	}
//	if r := picture.Retro; r != nil {
//		fmt.Println(picture.Variant, r.DisplayMode, len(r.Palette))
//		for _, cycle := range r.ColorCycling {
//			fmt.Println(cycle.Source, cycle.Low, cycle.High, cycle.Active)
//		}
//	}
//
// [NativeComponent] can refer to stored bytes by offset or by index into
// [Metadata.Native]. Retro details stay outside patches and transfers.
//
// # Comments and rights statements
//
// [Comments] includes EXIF UserComment and the x-default language alternative
// of XMP exif:UserComment. JPEG COM and unlocalized PNG text take precedence.
// Edits must fit all copies. A single EXIF or XMP copy limits a comment edit
// to one value. Use [RemoveComments] with [Registry.Sanitize] for cleanup.
// In PNG, setting [LicenseURL] updates the LicenseURL keyword and the XMP
// rights statement. [RemovePersonalData] removes both.
//
// # Merge and clear
//
// [Registry.PlanMerge] compares two normalized scopes. [Registry.PlanClear]
// plans removals from one scope. [EditOptions] selects fields, groups and
// optionally a frame. Check the returned error and [EditPlan] before writing
// its Patch to the target. For privacy cleanup use [Registry.Sanitize].
//
// # Editing metadata
//
// Use [Registry.Capabilities] to build a field selector. [FieldCapabilities]
// specifies the available operations for each field. [FieldConstraints]
// describes value syntax, limits and units. Use [Registry.Validate] to
// check a [Patch] without opening the file. The writer also checks the layout,
// native encodings and available space.
//
// A patch applies changes in order. [Set] replaces all values, [Add] appends
// to a multi-value field and [Remove] deletes the field. Leave Frame nil in
// a [Change] for global metadata. Frame indices start at zero.
// The registry expands [DPI] into native resolution fields before sending
// a patch to the adapter. Use "300" for equal axes or "300:150" for separate
// horizontal and vertical densities. [Gamma] changes the declaration only.
//
//	patch := metadata.Patch{
//		{Op: metadata.Set, Field: metadata.Title, Values: []string{"North Sea"}},
//		{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"coast"}},
//	}
//	err = registry.RewriteFile(ctx, "", "photo.jpg", "edited.jpg", patch)
//
// [Registry.RewriteFile] preserves the source format regardless of the
// destination extension. [Registry.UpdateFile] replaces the input in place.
// Both stage the result in the destination directory before renaming it.
// With [Registry.Update], supply separate input and output streams and discard
// partial output on error. Use errors.Is with [ErrUnsupported] for unavailable
// operations and [ErrInvalidPatch] for invalid changes.
//
// # Copying and converting
//
// To copy between existing images, pass the source fields and destination
// format to [Registry.MapToFormat]. Check the returned [TransferPlan] for
// skipped fields before applying its patch to the destination. The zero value
// of [TransferOptions] selects title, authors, comments, copyright, description,
// keywords and software. Use Fields for an explicit selection. All includes
// portable fields such as GPS, serial numbers, contacts and license terms.
// Strict rejects the plan if a selected source value cannot be transferred.
//
// For a newly encoded image, [Registry.PlanConversion] selects fields using
// [ConversionOptions]. The [github.com/rabenauge/picsetgo/metadata/decoded]
// package connects these policies to pixel encoding. [PolicyPreserve] can
// transfer personal data. [PolicyPrivacy] selects only title, copyright,
// pixel aspect ratio and pixel density.
// [PolicyPreserve], [PolicyTechnical] and [PolicyStrict] without an explicit
// field list also select the embedded ICC profile. [TransferPlan.CopyICC]
// requests a separate [Registry.SetICCProfile] after applying the patch.
// Other raw packets stay with their original containers.
// [TransferPlan.Warnings] reports changes to playback and preview counts.
// These warnings are advisory even in strict mode. [SkippedField.Path]
// includes a zero-based frame index for frame-local fields.
//
// # Removing sensitive information
//
// Ordinary edits can leave unreferenced bytes behind. Use [Registry.Sanitize]
// or [Registry.SanitizeFile] for targeted removal. Check CanSanitize in
// [Capabilities] and combine [Privacy] flags with bitwise OR. This example
// keeps copyright notices while removing recognized personal information.
//
//	actions := metadata.RemovePersonalData | metadata.KeepCopyright
//	err = registry.SanitizeFile(ctx, "", "photo.jpg", "public.jpg", actions)
//
// Review the result before publishing. Retained text, private fields and the
// visible image can still identify people.
package metadata
