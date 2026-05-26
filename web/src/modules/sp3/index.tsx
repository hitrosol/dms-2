import { Routes, Route } from 'react-router-dom';
import { Landing, Home, Settings, WorkspaceNew } from './workspaces/route';
import { DocumentPageCollab } from './documents/DocumentPageCollab';
import { TemplateGalleryPage } from './documents/templates/TemplateGalleryPage';
import { TemplateEditorPage } from './documents/templates/TemplateEditorPage';
import { WorkspaceAuditPage } from './audit/WorkspaceAuditPage';

export default function Sp3Module() {
  return (
    <Routes>
      <Route index element={<Landing />} />
      <Route path="workspaces/new" element={<WorkspaceNew />} />
      <Route path="workspaces/:id" element={<Home />} />
      <Route path="workspaces/:id/settings" element={<Settings />} />
      <Route path="workspaces/:id/templates" element={<TemplateGalleryPage />} />
      <Route path="workspaces/:id/templates/:tplId" element={<TemplateEditorPage />} />
      <Route path="workspaces/:id/audit" element={<WorkspaceAuditPage />} />
      <Route path="workspaces/:id/doc/:docId" element={<DocumentPageCollab />} />
    </Routes>
  );
}
