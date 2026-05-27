import { Routes, Route } from 'react-router-dom';
import { Landing, Home, Settings, WorkspaceNew } from './workspaces/route';
import { DocumentPageCollab } from './documents/DocumentPageCollab';
import { TemplateGalleryPage } from './documents/templates/TemplateGalleryPage';
import { TemplateEditorPage } from './documents/templates/TemplateEditorPage';
import { WorkspaceAuditPage } from './audit/WorkspaceAuditPage';
import { GlobalAuditPage } from './audit/GlobalAuditPage';
import { MyActivityPage } from './audit/MyActivityPage';
import { WorkspaceAnalyticsPage } from './analytics/WorkspaceAnalyticsPage';
import { GlobalAnalyticsPage } from './analytics/GlobalAnalyticsPage';
import { SearchResultsPage } from './search/SearchResultsPage';
import { GlobalSearchPage } from './search/GlobalSearchPage';

export default function Sp3Module() {
  return (
    <Routes>
      <Route index element={<Landing />} />
      <Route path="audit" element={<GlobalAuditPage />} />
      <Route path="me/audit" element={<MyActivityPage />} />
      <Route path="analytics" element={<GlobalAnalyticsPage />} />
      <Route path="search" element={<GlobalSearchPage />} />
      <Route path="workspaces/new" element={<WorkspaceNew />} />
      <Route path="workspaces/:id" element={<Home />} />
      <Route path="workspaces/:id/settings" element={<Settings />} />
      <Route path="workspaces/:id/templates" element={<TemplateGalleryPage />} />
      <Route path="workspaces/:id/templates/:tplId" element={<TemplateEditorPage />} />
      <Route path="workspaces/:id/audit" element={<WorkspaceAuditPage />} />
      <Route path="workspaces/:id/analytics" element={<WorkspaceAnalyticsPage />} />
      <Route path="workspaces/:id/search" element={<SearchResultsPage />} />
      <Route path="workspaces/:id/doc/:docId" element={<DocumentPageCollab />} />
    </Routes>
  );
}
