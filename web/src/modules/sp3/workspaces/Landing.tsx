import { FileText } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { EmptyState } from '@/components/EmptyState';

export function Landing() {
  return (
    <PageContainer>
      <EmptyState
        icon={FileText}
        title="Pilih workspace"
        description="Pilih workspace dari sidebar di kiri untuk mulai, atau buat workspace baru."
      />
    </PageContainer>
  );
}
