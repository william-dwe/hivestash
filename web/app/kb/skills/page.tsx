import { api, type Page } from "../../../lib";
import Frame from "../../frame";
import { Documents } from "../documents";

export default async function Skills() {
  const skills = (await api<Page[]>("/skills")) ?? [];
  return (
    <Frame icon="skill" title="Skills" about="Instructions your agents can load">
      <Documents heading="Skills" icon="skill" pages={skills} empty="No skills yet. Each one is a folder in skills/ with a SKILL.md." />
    </Frame>
  );
}
