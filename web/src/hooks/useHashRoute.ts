import { useState, useEffect } from "react";

export function useHashRoute() {
  const [route, setRoute] = useState(window.location.hash || "#/dashboard");
  useEffect(() => {
    const handler = () => setRoute(window.location.hash || "#/dashboard");
    window.addEventListener("hashchange", handler);
    return () => window.removeEventListener("hashchange", handler);
  }, []);
  return route.replace(/^#/, "");
}
