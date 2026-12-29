const media = matchMedia("(prefers-color-scheme:dark)");
let theme = "system";
try {
  theme = localStorage.getItem("msp-theme") || theme;
} catch {}
function applyTheme() {
  const dark = theme === "dark" || (theme === "system" && media.matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  document.querySelector("meta[name=theme-color]").content = dark ? "#050816" : "#090d1f";
}
media.addEventListener("change", applyTheme);
applyTheme();
