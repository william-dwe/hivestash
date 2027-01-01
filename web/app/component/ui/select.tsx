import Icon from "./icons";

// A dropdown with our own arrow, so that it looks the same in every browser.
export default function Select(props: React.ComponentProps<"select">) {
  return (
    <span className="select">
      <select {...props} />
      <Icon name="chevron" />
    </span>
  );
}
