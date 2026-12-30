package metadata

import "encoding/json"

// Field identifies a normalized metadata field. Adapters may expose
// additional keys through Capabilities.Fields.
type Field string

const (
	Title       Field = "title"
	Authors     Field = "authors"
	Comments    Field = "comments"
	Copyright   Field = "copyright"
	Description Field = "description"
	Keywords    Field = "keywords"
	Software    Field = "software"
	// PixelAspectRatio is physical pixel width:height.
	PixelAspectRatio Field = "pixelAspectRatio"
	// PixelsPerMeter is horizontal:vertical pixel density.
	PixelsPerMeter Field = "pixelsPerMeter"
)

// Fields holds UTF-8 text in source order. An absent key means unknown or
// absent. A single empty string represents a present, empty text value.
type Fields map[Field][]string

// NativeBlock identifies a native payload in its original encoding. Name may
// repeat (for example IFF ANNO chunks). JSON encodes Data as base64.
type NativeBlock struct {
	Frame    *int   `json:"frame,omitempty"` // Zero-based frame, or nil for global metadata.
	Standard string `json:"standard"`
	Name     string `json:"name"`
	Source   string `json:"source,omitempty"`
	Data     []byte `json:"data"`
}

// HardwareMetadata contains the public fields supplied by a hardware decoder.
type HardwareMetadata struct {
	System string          `json:"system"`
	Fields json.RawMessage `json:"fields,omitempty"`
}

// CameraMetadata reports capture fields available from the source. EXIF date
// and offset strings are kept as recorded, with absent values left empty.
type CameraMetadata struct {
	OffsetTime          string   `json:"offsetTime,omitempty"`
	OffsetTimeDigitized string   `json:"offsetTimeDigitized,omitempty"`
	SubSecTime          string   `json:"subSecTime,omitempty"`
	SubSecTimeOriginal  string   `json:"subSecTimeOriginal,omitempty"`
	SubSecTimeDigitized string   `json:"subSecTimeDigitized,omitempty"`
	CameraOwnerName     string   `json:"cameraOwnerName,omitempty"`
	LensSpecification   string   `json:"lensSpecification,omitempty"`
	LightSource         *int     `json:"lightSource,omitempty"`
	ExposureMode        *int     `json:"exposureMode,omitempty"`
	DigitalZoomRatio    *float64 `json:"digitalZoomRatio,omitempty"`
	SceneCaptureType    *int     `json:"sceneCaptureType,omitempty"`
	Contrast            *int     `json:"contrast,omitempty"`
	Saturation          *int     `json:"saturation,omitempty"`
	Sharpness           *int     `json:"sharpness,omitempty"`

	Make                     string   `json:"make,omitempty"`
	Model                    string   `json:"model,omitempty"`
	SerialNumber             string   `json:"serialNumber,omitempty"`
	LensMake                 string   `json:"lensMake,omitempty"`
	LensModel                string   `json:"lensModel,omitempty"`
	LensSerialNumber         string   `json:"lensSerialNumber,omitempty"`
	ISO                      int      `json:"iso,omitempty"`
	ExposureTime             *float64 `json:"exposureTime,omitempty"` // Seconds.
	FNumber                  *float64 `json:"fNumber,omitempty"`
	FocalLength              *float64 `json:"focalLength,omitempty"` // Millimeters.
	FocalLength35mm          int      `json:"focalLength35mm,omitempty"`
	ExposureCompensation     *float64 `json:"exposureCompensation,omitempty"` // EV.
	FocusDistance            *float64 `json:"focusDistance,omitempty"`        // Subject distance in meters.
	FocusAtInfinity          bool     `json:"focusAtInfinity,omitempty"`
	WhiteBalance             *int     `json:"whiteBalance,omitempty"`
	ExposureProgram          *int     `json:"exposureProgram,omitempty"`
	MeteringMode             *int     `json:"meteringMode,omitempty"`
	Flash                    *int     `json:"flash,omitempty"`     // EXIF flash bit field, including zero.
	FlashMode                *int     `json:"flashMode,omitempty"` // Bits 3 and 4 of Flash.
	FlashFired               *bool    `json:"flashFired,omitempty"`
	DateTimeOriginal         string   `json:"dateTimeOriginal,omitempty"`
	OffsetTimeOriginal       string   `json:"offsetTimeOriginal,omitempty"`
	ModifiedAt               string   `json:"modifiedAt,omitempty"`
	CaptureID                string   `json:"captureID,omitempty"`   // ImageUniqueID, also exposed as ImageID.
	SensorWidth              int      `json:"sensorWidth,omitempty"` // Declared RAW dimensions in pixels.
	SensorHeight             int      `json:"sensorHeight,omitempty"`
	SensorResolution         int64    `json:"sensorResolution,omitempty"` // Total sensor pixels.
	FocalPlaneXResolution    *float64 `json:"focalPlaneXResolution,omitempty"`
	FocalPlaneYResolution    *float64 `json:"focalPlaneYResolution,omitempty"`
	FocalPlaneResolutionUnit int      `json:"focalPlaneResolutionUnit,omitempty"`
}

// PreviewInfo describes a stored preview inspected without decoding pixels.
// Offset and Size identify its unchanged byte range when it occupies one.
type PreviewInfo struct {
	Type        PreviewType `json:"type,omitempty"`
	Valid       *bool       `json:"valid,omitempty"` // Nil until checked by decoding.
	Format      string      `json:"format,omitempty"`
	Source      string      `json:"source,omitempty"`
	Width       int         `json:"width,omitempty"`
	Height      int         `json:"height,omitempty"`
	Orientation int         `json:"orientation,omitempty"`
	Offset      *int64      `json:"offset,omitempty"` // Relative to the start of the image container.
	Size        int64       `json:"size,omitempty"`
}

// TextureLevel holds the texel dimensions of one mipmap level.
type TextureLevel struct {
	Width  uint32 `json:"width"`
	Height uint32 `json:"height,omitempty"`
	Depth  uint32 `json:"depth,omitempty"`
}

// TexturePosition is a pixel origin in video memory.
type TexturePosition struct {
	X uint32 `json:"x"`
	Y uint32 `json:"y"`
}

// TextureMetadata describes the declared GPU texture layout. API-specific
// format identifiers retain the values stored in the container.
type TextureMetadata struct {
	Name                   string              `json:"name,omitempty"`
	Type                   string              `json:"type,omitempty"`
	TextureFormat          string              `json:"textureFormat,omitempty"`
	TextureCount           uint32              `json:"textureCount,omitempty"` // Images or pictures, independent of mip levels and cube faces.
	IsArray                bool                `json:"isArray,omitempty"`
	Depth                  uint32              `json:"depth,omitempty"`
	ArraySize              uint32              `json:"arraySize,omitempty"` // Declared array count, in cubes for cubemaps.
	FaceCount              uint32              `json:"faceCount,omitempty"` // Faces per array element, or zero when unknown.
	CubeFaces              []string            `json:"cubeFaces,omitempty"`
	HasMipmaps             bool                `json:"hasMipmaps,omitempty"` // May be set even if the exact count is unavailable.
	MipmapCount            uint32              `json:"mipmapCount,omitempty"`
	MipmapLevels           []TextureLevel      `json:"mipmapLevels,omitempty"`
	GenerateMipmaps        bool                `json:"generateMipmaps,omitempty"`
	ByteOrder              string              `json:"byteOrder,omitempty"`
	TypeSize               uint32              `json:"typeSize,omitempty"`
	GLType                 uint32              `json:"glType,omitempty"`
	GLFormat               uint32              `json:"glFormat,omitempty"`
	GLInternalFormat       uint32              `json:"glInternalFormat,omitempty"`
	GLBaseInternalFormat   uint32              `json:"glBaseInternalFormat,omitempty"`
	VKFormat               *uint32             `json:"vkFormat,omitempty"`
	DXGIFormat             *uint32             `json:"dxgiFormat,omitempty"`
	FourCC                 string              `json:"fourCC,omitempty"`
	GPUCompression         string              `json:"gpuCompression,omitempty"`
	SupercompressionScheme *uint32             `json:"supercompressionScheme,omitempty"`
	BlockWidth             uint16              `json:"blockWidth,omitempty"`
	BlockHeight            uint16              `json:"blockHeight,omitempty"`
	BlockDepth             uint16              `json:"blockDepth,omitempty"`
	BytesPerBlock          uint16              `json:"bytesPerBlock,omitempty"`
	BitsPerBlock           uint32              `json:"bitsPerBlock,omitempty"`
	BitsPerPixel           uint32              `json:"bitsPerPixel,omitempty"`
	BitsPerPixelExact      float64             `json:"bitsPerPixelExact,omitempty"` // Fractional rates, e.g. ASTC 6x6.
	AlphaMode              string              `json:"alphaMode,omitempty"`
	SRGB                   bool                `json:"sRGB,omitempty"`
	Swizzle                string              `json:"swizzle,omitempty"`
	WrapMode               map[string]string   `json:"wrapMode,omitempty"`   // Per texture coordinate.
	FilterMode             map[string]string   `json:"filterMode,omitempty"` // Minification and magnification.
	PaletteFormat          string              `json:"paletteFormat,omitempty"`
	PaletteCount           uint32              `json:"paletteCount,omitempty"`
	PaletteEntries         uint32              `json:"paletteEntries,omitempty"` // Total entries across the palettes.
	Platform               string              `json:"platform,omitempty"`
	VRAMPosition           *TexturePosition    `json:"vramPosition,omitempty"`
	NativeFlags            map[string]uint32   `json:"nativeFlags,omitempty"`
	KeyValueMetadata       map[string][]string `json:"keyValueMetadata,omitempty"` // Text values in file order. Native holds binary values.
}

// Metadata describes a container or a decoded image. Fields holds global
// normalized values and FrameFields holds values by zero-based frame index.
// FieldSources and FrameSources retain decoded declarations. Conflicts and
// FrameConflicts list fields with different declarations within each scope.
// Animation, Descriptive, Camera, Color, GPS, HDR, Location, Retro, Rights,
// Technical and Texture group available details.
// Unknown dimensions are zero and omitted from JSON. Native retains original
// payloads. DecoderFields holds decoder-specific information as a JSON object.
type Metadata struct {
	Document       *DocumentMetadata    `json:"document,omitempty"`
	PXR            *PXRMetadata         `json:"pxr,omitempty"`
	SER            *SERMetadata         `json:"ser,omitempty"`
	XISF           *XISFMetadata        `json:"xisf,omitempty"`
	FITS           *FITSMetadata        `json:"fits,omitempty"`
	MPF            *MPImage             `json:"mpf,omitempty"`
	Format         string               `json:"format,omitempty"`
	Variant        string               `json:"variant,omitempty"`
	Width          int                  `json:"width,omitempty"`
	Height         int                  `json:"height,omitempty"`
	Fields         Fields               `json:"fields,omitempty"`
	FieldSources   FieldSources         `json:"fieldSources,omitempty"`
	Conflicts      []Field              `json:"conflicts,omitempty"`
	FrameSources   map[int]FieldSources `json:"frameSources,omitempty"`
	FrameConflicts map[int][]Field      `json:"frameConflicts,omitempty"`
	PageIndex      *int                 `json:"pageIndex,omitempty"` // Zero-based selected page, if applicable.
	PageCount      int                  `json:"pageCount,omitempty"`
	Animation      *AnimationMetadata   `json:"animation,omitempty"`
	FrameFields    []Fields             `json:"frameFields,omitempty"`
	Descriptive    *DescriptiveMetadata `json:"descriptive,omitempty"`
	Location       *LocationMetadata    `json:"location,omitempty"`
	GPS            *GPSMetadata         `json:"gps,omitempty"`
	HDR            *HDRMetadata         `json:"hdr,omitempty"`
	Color          *ColorMetadata       `json:"color,omitempty"`
	Technical      *TechnicalMetadata   `json:"technical,omitempty"`
	Rights         *RightsMetadata      `json:"rights,omitempty"`
	Camera         *CameraMetadata      `json:"camera,omitempty"`
	Previews       []PreviewInfo        `json:"previews,omitempty"`
	Texture        *TextureMetadata     `json:"texture,omitempty"`
	Retro          *RetroMetadata       `json:"retro,omitempty"`
	Native         []NativeBlock        `json:"native,omitempty"`
	DecoderFields  json.RawMessage      `json:"decoderFields,omitempty"`
	Hardware       *HardwareMetadata    `json:"hardware,omitempty"`
	Warnings       []string             `json:"warnings,omitempty"`
}

// MPImage describes the selected MPO record. Offset and Size identify its
// JPEG in the original file. Type holds the low 24 MP attribute bits.
// Dependent image numbers are one-based, with zero meaning no reference.
type MPImage struct {
	IndividualImageNumber *uint32  `json:"individualImageNumber,omitempty"`
	BaseViewpointNumber   *uint32  `json:"baseViewpointNumber,omitempty"`
	ConvergenceAngle      *float64 `json:"convergenceAngle,omitempty"`
	BaselineLength        *float64 `json:"baselineLength,omitempty"`
	VerticalDivergence    *float64 `json:"verticalDivergence,omitempty"`
	Offset                int64    `json:"offset"`
	Size                  int64    `json:"size"`
	Type                  uint32   `json:"type"`
	Representative        bool     `json:"representative"`
	DependentParent       bool     `json:"dependentParent,omitempty"`
	DependentChild        bool     `json:"dependentChild,omitempty"`
	DependentImage1       uint16   `json:"dependentImage1,omitempty"`
	DependentImage2       uint16   `json:"dependentImage2,omitempty"`
}
