import { Routes, Route, Navigate } from 'react-router-dom';
import { UsersListPage } from './users/UsersListPage';
import { PartnerList, PartnerDetail, PartnerNew } from './partners/route';

export default function CoreModule() {
  return (
    <Routes>
      <Route index element={<Navigate to="users" replace />} />
      <Route path="users" element={<UsersListPage />} />
      <Route path="partner" element={<PartnerList />} />
      <Route path="partner/new" element={<PartnerNew />} />
      <Route path="partner/:id" element={<PartnerDetail />} />
      <Route path="groups" element={<div>Groups (placeholder)</div>} />
      <Route path="permissions" element={<div>Permissions (placeholder)</div>} />
      <Route path="modules" element={<div>Modules (placeholder)</div>} />
      <Route path="settings" element={<div>Settings (placeholder)</div>} />
      <Route path="audit" element={<div>Audit Log (placeholder)</div>} />
      <Route path="sessions" element={<div>Sessions (placeholder)</div>} />
    </Routes>
  );
}
