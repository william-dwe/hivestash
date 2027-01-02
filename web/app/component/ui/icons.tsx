// The shared ones are Hivellama's. Inline, so that the page loads nothing from elsewhere.
const paths = {
  hive: "M12 2l8.5 5v10L12 22l-8.5-5V7z M12 8l3.5 2v4L12 16l-3.5-2v-4z",
  link: "M10 14a4 4 0 0 0 5.700 0l3-3a4 4 0 0 0-5.700-5.700l-1 1M14 10a4 4 0 0 0-5.700 0l-3 3a4 4 0 0 0 5.700 5.700l1-1",
  key: "M8 11a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM11 12l8-8M16 7l3 3M14 9l2 2",
  apps: "M5 8h14v11H5z M12 8V4 M9 13h.01 M15 13h.01",
  book: "M4 5a3 3 0 0 1 3-2h13v15H7a3 3 0 0 0-3 3z M4 21V5 M8 7h8",
  inbox: "M4 13l2-8h12l2 8v6H4z M4 13h5l1 2h4l1-2h5",
  skill: "M13 3 5 14h6l-1 7 8-11h-6z",
  pages: "M6 3h9l4 4v14H6z M14 3v5h5 M9 13h7 M9 17h7",
  eye: "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z",
  chevron: "M9 6l6 6-6 6",
  copy: "M9 9h11v11H9zM5 15H4V4h11v1",
  search: "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM16 16l4.500 4.500",
  filter: "M4 5h16l-6 7v7l-4-2v-5z",
  check: "M5 13l4 4L19 7",
  edit: "M4 20h4L19 9l-4-4L4 16z M13 7l4 4",
  review: "M9 4h6v3H9z M9 5H5v16h14V5h-4 M9 14l2 2 4-4",
  plus: "M12 5v14M5 12h14",
  trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5",
  sun: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.500 1.500M17.500 17.500 19 19M19 5l-1.500 1.500M6.500 17.500 5 19",
  moon: "M20 14.500A8 8 0 0 1 9.500 4a8 8 0 1 0 10.500 10.500z",
  menu: "M4 7h16 M4 12h16 M4 17h16",
  close: "M6 6l12 12 M18 6L6 18",
  out: "M9 4H5v16h4M16 8l4 4-4 4M20 12H9",
};

export type IconName = keyof typeof paths;

export default function Icon({ name, className }: { name: IconName; className?: string }) {
  return (
    <svg className={className} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={paths[name]} />
    </svg>
  );
}
