"use client";

import Icon from "../ui/icons";

export default function ThemeButton() {
  const toggle = () => {
    const dark = document.documentElement.classList.toggle("dark");
    localStorage.setItem("hive-theme", dark ? "dark" : "light");
  };
  return (
    <button type="button" className="btn icon ghost theme" aria-label="Switch light or dark mode" title="Switch light or dark mode" onClick={toggle}>
      <Icon name="sun" className="sun" />
      <Icon name="moon" className="moon" />
    </button>
  );
}
