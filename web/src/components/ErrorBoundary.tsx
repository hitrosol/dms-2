import { Component, ErrorInfo, ReactNode } from 'react';
import { AlertTriangle } from 'lucide-react';
import { Card } from '@/ui/card';

interface Props {
  children: ReactNode;
  fallback?: ReactNode;
}
interface State {
  error: Error | null;
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('UI error:', error, info);
  }

  render() {
    if (this.state.error) {
      if (this.props.fallback) return this.props.fallback;
      return (
        <Card className="p-6 border-destructive/30">
          <div className="flex items-start gap-3">
            <AlertTriangle className="w-5 h-5 text-destructive shrink-0 mt-0.5" />
            <div className="flex-1">
              <h3 className="font-medium text-foreground">Terjadi kesalahan</h3>
              <p className="mt-1 text-sm text-muted-foreground">
                {this.state.error.message}
              </p>
              <button
                onClick={() => this.setState({ error: null })}
                className="mt-3 text-sm text-primary hover:underline"
              >
                Coba lagi
              </button>
            </div>
          </div>
        </Card>
      );
    }
    return this.props.children;
  }
}
