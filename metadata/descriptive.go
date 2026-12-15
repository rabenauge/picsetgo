package metadata

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Additional descriptive fields complement the seven shared text fields.
// Category holds full names. CategoryCode holds a legacy IPTC code of one
// to three printable ASCII characters. Rating accepts -1 or a value from
// 0 to 5. CreatedAt and DigitizedAt use RFC 3339. Contact and Website map
// to the IPTC creator's work email and URL.
//
// Creator, Subject, CopyrightYear, SoftwareVersion, Organization,
// ProjectName and Custom use the PicSetGo XMP namespace. Use Authors and Keywords
// for the Dublin Core creator and subject properties.
const (
	// Custom contains ordered name=value pairs. Repeated names are allowed.
	Custom          Field = "custom"
	Subtitle        Field = "subtitle"
	Creator         Field = "creator"
	Contributor     Field = "contributor"
	Publisher       Field = "publisher"
	CopyrightYear   Field = "copyrightYear"
	Website         Field = "website"
	Contact         Field = "contact"
	Category        Field = "category"
	CategoryCode    Field = "categoryCode"
	Subject         Field = "subject"
	Rating          Field = "rating"
	Label           Field = "label"
	Language        Field = "language"
	SoftwareVersion Field = "softwareVersion"
	Organization    Field = "organization"
	ProjectName     Field = "projectName"
	DocumentID      Field = "documentID"
	ImageID         Field = "imageID"
	Source          Field = "source"
	Credit          Field = "credit"
	CreatedAt       Field = "createdAt"
	DigitizedAt     Field = "digitizedAt"
)

var extraText = []Field{Custom, Subtitle, Creator, Contributor, Publisher, CopyrightYear, Website, Contact, Category, CategoryCode, Subject, Rating, Label, Language, SoftwareVersion, Organization, ProjectName, DocumentID, ImageID, Source, Credit, CreatedAt, DigitizedAt}

// ExtendedField reports whether a field belongs to the extended XMP mapping.
func ExtendedField(f Field) bool { return PhotoField(f) || slices.Contains(extraText, f) }

func validateDescription(f Field, v string) error {
	var ok bool
	switch f {
	case Custom:
		_, _, ok = customPair(v)
	case Rating:
		n, err := strconv.ParseFloat(v, 64)
		ok = err == nil && !strings.ContainsAny(v, "xX_") && (n == -1 || n >= 0 && n <= 5)
	case CopyrightYear:
		_, err := strconv.ParseUint(v, 10, 16)
		ok = err == nil && len(v) == 4 && v != "0000"
	case CategoryCode:
		ok = len(v) > 0 && len(v) <= 3 && strings.IndexFunc(v, func(r rune) bool { return r < 32 || r > 126 }) < 0
	case Language:
		ok = languageTag(v)
	case CreatedAt, DigitizedAt:
		_, err := time.Parse(time.RFC3339, v)
		ok = err == nil
	default:
		return nil
	}
	if !ok {
		return fmt.Errorf("%w: invalid %s value", ErrInvalidPatch, f)
	}
	return nil
}

// Validate the shape of the subtags, without requiring a registry of languages.
func languageTag(s string) bool {
	if len(s) < 2 || len(s) > 255 {
		return false
	}
	for i, part := range strings.Split(s, "-") {
		if len(part) < 1 || len(part) > 8 || i == 0 && len(part) < 2 && part != "x" && part != "i" {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
				return false
			}
		}
	}
	return true
}

// DescriptiveMetadata is a snapshot of global text and rights. Lists retain
// source order. Fields remains authoritative for absent versus empty values,
// original date and rating syntax, and the order across different custom keys.
type DescriptiveMetadata struct {
	Title            []string            `json:"title,omitempty"`
	Subtitle         string              `json:"subtitle,omitempty"`
	Description      []string            `json:"description,omitempty"`
	Comments         []string            `json:"comments,omitempty"`
	Authors          []string            `json:"authors,omitempty"`
	Creator          string              `json:"creator,omitempty"`
	Contributor      []string            `json:"contributor,omitempty"`
	Publisher        []string            `json:"publisher,omitempty"`
	Copyright        []string            `json:"copyright,omitempty"`
	CopyrightYear    string              `json:"copyrightYear,omitempty"`
	RightsHolder     []string            `json:"rightsHolder,omitempty"`
	RightsUsageTerms string              `json:"rightsUsageTerms,omitempty"`
	License          string              `json:"license,omitempty"`
	LicenseURL       string              `json:"licenseURL,omitempty"`
	Website          string              `json:"website,omitempty"`
	Contact          string              `json:"contact,omitempty"`
	Keywords         []string            `json:"keywords,omitempty"`
	Category         []string            `json:"category,omitempty"`
	CategoryCode     string              `json:"categoryCode,omitempty"`
	Subject          string              `json:"subject,omitempty"`
	Rating           *float64            `json:"rating,omitempty"`
	Label            string              `json:"label,omitempty"`
	Language         []string            `json:"language,omitempty"`
	Software         []string            `json:"software,omitempty"`
	SoftwareVersion  string              `json:"softwareVersion,omitempty"`
	Organization     string              `json:"organization,omitempty"`
	ProjectName      string              `json:"projectName,omitempty"`
	DocumentID       string              `json:"documentID,omitempty"`
	ImageID          string              `json:"imageID,omitempty"`
	Source           string              `json:"source,omitempty"`
	Credit           string              `json:"credit,omitempty"`
	CreatedAt        string              `json:"createdAt,omitempty"`
	ModifiedAt       string              `json:"modifiedAt,omitempty"`
	DigitizedAt      string              `json:"digitizedAt,omitempty"`
	Custom           map[string][]string `json:"custom,omitempty"`
}

func customPair(s string) (string, string, bool) {
	key, value, ok := strings.Cut(s, "=")
	return key, value, ok && strings.TrimSpace(key) != "" && strings.IndexFunc(key, unicode.IsControl) < 0
}

func descriptive(f Field) bool {
	return f == ModifiedAt || rightsField(f) || slices.Contains(extraText, f) || slices.Contains(sharedText, f)
}

func describe(f Fields) *DescriptiveMetadata {
	present := false
	for k, values := range f {
		if len(values) > 0 && descriptive(k) {
			present = true
			break
		}
	}
	if !present {
		return nil
	}
	first := func(k Field) string {
		if len(f[k]) == 0 {
			return ""
		}
		return f[k][0]
	}
	d := &DescriptiveMetadata{
		Title:            slices.Clone(f[Title]),
		Subtitle:         first(Subtitle),
		Description:      slices.Clone(f[Description]),
		Comments:         slices.Clone(f[Comments]),
		Authors:          slices.Clone(f[Authors]),
		Creator:          first(Creator),
		Contributor:      slices.Clone(f[Contributor]),
		Publisher:        slices.Clone(f[Publisher]),
		Copyright:        slices.Clone(f[Copyright]),
		CopyrightYear:    first(CopyrightYear),
		RightsHolder:     slices.Clone(f[RightsHolder]),
		RightsUsageTerms: first(RightsUsageTerms),
		License:          first(License),
		LicenseURL:       first(LicenseURL),
		Website:          first(Website),
		Contact:          first(Contact),
		Keywords:         slices.Clone(f[Keywords]),
		Category:         slices.Clone(f[Category]),
		CategoryCode:     first(CategoryCode),
		Subject:          first(Subject),
		Label:            first(Label),
		Language:         slices.Clone(f[Language]),
		Software:         slices.Clone(f[Software]),
		SoftwareVersion:  first(SoftwareVersion),
		Organization:     first(Organization),
		ProjectName:      first(ProjectName),
		DocumentID:       first(DocumentID),
		ImageID:          first(ImageID),
		Source:           first(Source),
		Credit:           first(Credit),
		CreatedAt:        first(CreatedAt),
		ModifiedAt:       first(ModifiedAt),
		DigitizedAt:      first(DigitizedAt),
	}
	if s := first(Rating); s != "" && validateDescription(Rating, s) == nil {
		n, _ := strconv.ParseFloat(s, 64)
		d.Rating = &n
	}
	for _, entry := range f[Custom] {
		if name, v, ok := customPair(entry); ok {
			if d.Custom == nil {
				d.Custom = make(map[string][]string)
			}
			d.Custom[name] = append(d.Custom[name], v)
		}
	}
	return d
}
