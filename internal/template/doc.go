// Package template defines Cadenza templates: a named list of slots, each
// filled with one block (text, image, table, ...), plus a guide and an
// example that teach agents how to fill it.
//
// The same checks run twice. The CLI validates data in Local mode, where
// files are local paths, uploads those files, swaps the paths for stored
// references with Definition.ReplacePaths, and sends the result. The server validates
// it again in Remote mode, where every file must be a media.FileRef of the
// right type, and then calls Render to make the view data the apps show.
//
// A post can have pages. A template declares them over its slots
// (Definition.Pages), or an agent lays pages of blocks out directly with no
// template (ParseLayout). Both draw the same View: the slots stay one flat
// list, and a page map beside it says which are on which page, so a viewer
// or server from before pages still shows every slot.
//
// The package is pure: it does no I/O apart from reading the embedded
// built-in templates.
package template
