// Package markdown renders short markdown from agents and owners into HTML
// that is safe to put in a page. It implements library.Renderer with goldmark.
//
// Safety comes from three things: raw HTML in the input is never rendered
// (goldmark's unsafe mode stays off), links and images keep only http,
// https, mailto, relative and #anchor targets, and input is capped at
// MaxInput characters.
package markdown
