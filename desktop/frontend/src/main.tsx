import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@fontsource/chivo/500.css";
import "@fontsource/chivo/600.css";
import "@fontsource/chivo/700.css";
import "./styles.css";
import App from "./App";

const container = document.getElementById("root");
if (!container) {
  throw new Error("缺少 #root 容器");
}

createRoot(container).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
