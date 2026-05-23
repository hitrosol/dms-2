import { Routes, Route } from 'react-router-dom';
import { Landing, Home, Settings, WorkspaceNew } from './workspaces/route';
import { DocumentPageCollab } from './documents/DocumentPageCollab';

export default function Sp3Module() {
  return (
    <Routes>
      <Route index element={<Landing />} />
      <Route path="workspaces/new" element={<WorkspaceNew />} />
      <Route path="workspaces/:id" element={<Home />} />
      <Route path="workspaces/:id/settings" element={<Settings />} />
      <Route path="workspaces/:id/doc/:docId" element={<DocumentPageCollab />} />
    </Routes>
  );
}
