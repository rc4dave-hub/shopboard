import { Component, StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import App from './App.tsx'
import { AuthProvider } from './auth.tsx'
import { ThemeProvider } from './theme.tsx'
import { ToastProvider } from './toast.tsx'
import './index.css'

class AppBoundary extends Component<{ children: ReactNode }, { message: string }> {
  state = { message: '' }

  static getDerivedStateFromError(error: Error) {
    return { message: error.message || 'Something went wrong' }
  }

  render() {
    if (this.state.message) {
      return (
        <div className="grid h-dvh place-items-center px-6 text-center">
          <div>
            <p className="text-lg font-semibold">Shopboard hit a problem</p>
            <p className="mt-2 max-w-md text-sm text-muted">{this.state.message}</p>
            <button type="button" className="mt-4 text-sm font-medium text-accent" onClick={() => window.location.reload()}>
              Reload
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <AppBoundary>
      <ThemeProvider>
        <ToastProvider>
          <AuthProvider>
            <BrowserRouter>
              <App />
            </BrowserRouter>
          </AuthProvider>
        </ToastProvider>
      </ThemeProvider>
    </AppBoundary>
  </StrictMode>,
)
