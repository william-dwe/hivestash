import { api, type Page } from "../../../lib";
import { Documents, Header } from "../documents";

export default async function Skills() {
  const skills = (await api<Page[]>("/skills")) ?? [];
  return (
    <>
      <Header current="/kb/skills" />
      <Documents pages={skills} icon="skill" empty="No skills yet. Each one is a folder in skills/ with a SKILL.md." />
    </>
  );
}
