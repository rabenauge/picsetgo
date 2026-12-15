package metadata

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Additional descriptive fields complement the seven shared text fields.
// Category holds full names. CategoryCode holds a legacy IPTC code of one
// to three printable ASCII characters. Rating accepts -1 or a value from
// 0 to 5. CreatedAt and DigitizedAt use RFC 3339. Contact and Website map
// to the IPTC creator's work email and URL.
//
// Creator, Subject, CopyrightYear, SoftwareVersion, Organization and
// ProjectName use the PicSetGo XMP namespace. Use Authors and Keywords
// for the Dublin Core creator and subject properties.
const (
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

var extraText = []Field{Subtitle, Creator, Contributor, Publisher, CopyrightYear, Website, Contact, Category, CategoryCode, Subject, Rating, Label, Language, SoftwareVersion, Organization, ProjectName, DocumentID, ImageID, Source, Credit, CreatedAt, DigitizedAt}

// ExtendedField reports whether a field belongs to the extended XMP mapping.
func ExtendedField(f Field) bool { return PhotoField(f) || slices.Contains(extraText, f) }

func validateDescription(f Field, v string) error {
	var ok bool
	switch f {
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
