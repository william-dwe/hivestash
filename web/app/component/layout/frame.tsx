import Icon, { type IconName } from "../ui/icons";
import ThemeButton from "./theme";

// The header and scrolling area that every signed-in page sits in.
export default function Frame({ icon, title, about, children }: {
  icon: IconName; title: React.ReactNode; about?: React.ReactNode; children: React.ReactNode;
}) {
  return (
    <>
      <header className="top">
        <div className="grow">
          <h1><Icon name={icon} />{title}</h1>
          {about && <p className="muted">{about}</p>}
        </div>
        <ThemeButton />
      </header>
      <div className="scroll-region">
        <div className="content">{children}</div>
      </div>
    </>
  );
}
