import { Routes, Route, Navigate } from 'react-router-dom';

export default function CoreModule() {
  return (
    <Routes>
      <Route index element={<Navigate to="users" replace />} />
      <Route path="users" element={<div>User list (todo Task 44)</div>} />
      <Route path="persons" element={<div>Persons (placeholder)</div>} />
      <Route path="groups" element={<div>Groups (placeholder)</div>} />
      <Route path="permissions" element={<div>Permissions (placeholder)</div>} />
      <Route path="modules" element={<div>Modules (placeholder)</div>} />
      <Route path="settings" element={<div>Settings (placeholder)</div>} />
      <Route path="audit" element={<div>Audit Log (placeholder)</div>} />
      <Route path="sessions" element={<div>Sessions (placeholder)</div>} />
    </Routes>
  );
}
