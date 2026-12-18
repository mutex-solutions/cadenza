// Where this web app finds the Cadenza API. Empty: the server that serves
// this page. The cadenza-web image (web.Dockerfile) answers /config.js itself
// with CADENZA_API_URL, e.g. { apiUrl: "https://cadenza-api.example.com" },
// and `cadenza-web pages` replaces this file the same way for Cloudflare Pages.
window.cadenzaConfig = { apiUrl: "" };
