package domain

// The three places a link's target can lie.
const (
	LinkWithin     = "within"
	LinkOutside    = "outside"
	LinkUnresolved = "unresolved"
)

// TreeLink is one filesystem link. Target is repository-relative and set only
// when Kind is LinkWithin: an outside target is never named, and an unresolved
// one leads nowhere.
type TreeLink struct {
	Path   string
	Target string
	Kind   string
}
