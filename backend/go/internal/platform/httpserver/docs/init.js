"use strict";

const selector = document.querySelector("#spec");
if (new URLSearchParams(location.search).get("api") === "health") {
  selector.selectedIndex = 1;
}
selector.addEventListener("change", () => {
  location.assign(selector.selectedIndex === 1 ? "/docs?api=health" : "/docs");
});
document.querySelector("#yaml").href = selector.value;

// Hosted flows require browser navigation. Provider callbacks must never
// prompt developers to paste codes or signed logout tokens into the UI.
const providerOperations = new Set([
  "/api/v1/auth/login", "/api/v1/auth/register", "/api/v1/auth/recover",
  "/api/v1/auth/callback", "/api/v1/auth/backchannel-logout",
  "/api/v1/me/security-settings", "/api/v1/me/contact-settings",
]);

SwaggerUIBundle({
  dom_id: "#swagger-ui",
  url: selector.value,
  validatorUrl: null,
  queryConfigEnabled: false,
  persistAuthorization: false,
  deepLinking: true,
  plugins: [() => ({
    components: { authorizeBtn: () => null, authorizeOperationBtn: () => null },
    statePlugins: {
      spec: {
        wrapSelectors: {
          allowTryItOutFor: (allow) => (path, method) =>
            !providerOperations.has(path) && allow(path, method),
        },
      },
    },
  })],
  requestInterceptor(request) {
    const target = new URL(request.url, location.origin);
    if (target.origin !== location.origin) {
      throw new Error("Only same-origin requests are allowed.");
    }
    request.credentials = "same-origin";
    return request;
  },
});
