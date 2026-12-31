const paths = {
  hive: "M12 2l8.5 5v10L12 22l-8.5-5V7z M12 8l3.5 2v4L12 16l-3.5-2v-4z",
  pages: "M6 3h9l4 4v14H6z M14 3v5h5 M9 13h7 M9 17h7",
  inbox: "M4 13l2-8h12l2 8v6H4z M4 13h5l1 2h4l1-2h5",
  agents: "M5 8h14v11H5z M12 8V4 M9 13h.01 M15 13h.01",
  key: "M14 10a4 4 0 1 0-3.5 4L9 15.5H7v2H5v2H3v-3l5.6-5.6A4 4 0 0 1 14 10z M15 8h.01",
  book: "M4 5a3 3 0 0 1 3-2h13v15H7a3 3 0 0 0-3 3z M4 21V5 M8 7h8",
  skill: "M13 3L5 14h6l-1 7 8-11h-6z",
  menu: "M4 7h16 M4 12h16 M4 17h16",
  close: "M6 6l12 12 M18 6L6 18",
  out: "M10 4H5v16h5 M14 8l4 4-4 4 M18 12H9",
};

export default function Icon({ name }: { name: keyof typeof paths }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={paths[name]} />
    </svg>
  );
}
