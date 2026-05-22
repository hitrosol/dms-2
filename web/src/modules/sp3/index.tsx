import { Routes, Route, Navigate } from 'react-router-dom';
import { WorkspaceList, WorkspaceNew, WorkspaceDetail } from './workspaces/route';

export default function Sp3Module() {
  return (
    <Routes>
      <Route index element={<Navigate to="workspaces" replace />} />
      <Route path="workspaces" element={<WorkspaceList />} />
      <Route path="workspaces/new" element={<WorkspaceNew />} />
      <Route path="workspaces/:id" element={<WorkspaceDetail />} />
    </Routes>
  );
}
