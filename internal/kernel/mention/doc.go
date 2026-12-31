// Package mention finds the @names in a Markdown text: the ones a reader sees
// as running text, never those in code, links, addresses or HTML. Naming a
// person can share with them, so where a text can be read two ways it finds
// nothing. The apps light a name exactly where it is found (Apart). It knows no people: whether somebody has the name is for the caller.
//
// testdata/names.json says what counts and what doesn't, for the apps too.
package mention
