package update

import (
	"strings"

	"ai-dlc/internal/base"
)

// cloneRefKind is how a ref a caller names is looked for.
type cloneRefKind int

const (
	cloneMain   cloneRefKind = iota // upstream's main under any of its names
	cloneID                         // hex: an id or the start of one, never a name
	cloneTag                        // a tag by its full name
	cloneBranch                     // a branch by its full name
	cloneName                       // a tag of that name, else a branch
	cloneAsIs                       // an expression no ref can be called, as v1~2
)

// cloneRef says how ref is looked for, and the bare name for a tag or a branch.
func cloneRef(ref string) (kind cloneRefKind, name string) {
	switch ref {
	case "HEAD", "main", "refs/heads/main", "origin/main", "origin/HEAD":
		return cloneMain, "main"
	}
	hex := true
	for i := 0; i < len(ref); i++ {
		hex = hex && base.IsXDigitC(ref[i])
	}
	if hex {
		return cloneID, ref
	}
	kind, name = cloneName, ref
	for _, p := range []struct {
		prefix string
		kind   cloneRefKind
	}{{"refs/tags/", cloneTag}, {"refs/heads/", cloneBranch}, {"origin/", cloneBranch}} {
		if after, ok := strings.CutPrefix(ref, p.prefix); ok {
			kind, name = p.kind, after
			break
		}
	}
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, " ~^:?*[\\\x7f") || strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return cloneAsIs, ref
	}
	return kind, name
}

// cloneTrimURL is an address with what two spellings of one place differ in taken off: file:// ahead of it, and
// slashes at its end.
func cloneTrimURL(u string) string { return strings.TrimRight(strings.TrimPrefix(u, "file://"), "/") }

// cloneRemote says whether an address is another machine's or a URL, and no path of this one.
func cloneRemote(u string) bool {
	at := strings.IndexByte(u, '@')
	return strings.Contains(u, "://") || at >= 0 && strings.Contains(u[at:], ":")
}

// cloneSignIn says whether git's words name a sign-in that failed. It chooses the advice, never the answer.
func cloneSignIn(said string) bool {
	said = base.LowerASCII(said)
	for _, s := range []string{"terminal prompts disabled", "could not read username", "could not read password", "authentication failed",
		"permission denied (publickey", "access denied", "repository not found", "host key verification failed"} {
		if strings.Contains(said, s) {
			return true
		}
	}
	return false
}
