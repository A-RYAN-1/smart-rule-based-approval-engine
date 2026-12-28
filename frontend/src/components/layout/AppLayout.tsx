import { ReactNode } from 'react';
import { Menu } from 'lucide-react';
import { AppSidebar } from './AppSidebar';
import { Button } from '@/components/ui/button';
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { useAuth } from '@/contexts/AuthContext';
import { PageLoader } from '@/components/PageLoader';
import { Navigate } from 'react-router-dom';

interface AppLayoutProps {
  children: ReactNode;
}

export function AppLayout({ children }: AppLayoutProps) {
  const { isAuthenticated, isLoading } = useAuth();

  if (isLoading) {
    return <PageLoader />;
  }

  if (!isAuthenticated) {
    return <Navigate to="/auth" replace />;
  }

  return (
    <div className="flex h-dvh w-full flex-col overflow-hidden bg-background md:flex-row">
      <header className="flex items-center gap-2 border-b border-border px-2 py-1 md:hidden">
        <Sheet>
          <SheetTrigger asChild>
            <Button variant="ghost" size="icon" className="h-11 w-11" aria-label="Open menu">
              <Menu className="h-5 w-5" />
            </Button>
          </SheetTrigger>
          <SheetContent side="left" className="w-72 [&_nav_a]:min-h-11 bg-sidebar p-0 text-sidebar-foreground">
            <SheetTitle className="sr-only">Menu</SheetTitle>
            <SheetDescription className="sr-only">Pages and sign out</SheetDescription>
            <AppSidebar drawer />
          </SheetContent>
        </Sheet>
        <span className="text-sm font-semibold">ApprovalGenie</span>
      </header>
      <div className="hidden h-full md:block">
        <AppSidebar />
      </div>
      <main className="flex-1 min-w-0 min-h-0 overflow-y-auto">
        <div className="container py-6 px-3 md:px-8 max-w-7xl">
          {children}
        </div>
      </main>
    </div>
  );
}
