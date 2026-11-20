import { Outlet, Link, useLocation } from 'react-router-dom'
import { Menu, X, LogOut, Settings, Plus, Home } from 'lucide-react'
import { useAuth } from '@/modules/auth/hooks/useAuth'
import { useState } from 'react'

export function Layout() {
  const location = useLocation()
  const { user, logout, loading } = useAuth()
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)

  const navigation: { name: string; href: string; icon: typeof Home; onClick?: () => void }[] = [
    { name: 'Dashboard', href: '/dashboard', icon: Home },
    { name: 'New Link', href: '/dashboard', icon: Plus, onClick: () => setMobileMenuOpen(false) },
    { name: 'Settings', href: '/settings', icon: Settings },
  ]

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="animate-spin rounded-full h-12 w-12 border-4 border-primary-600 border-t-transparent"></div>
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-gray-50">
      {/* Header */}
      <header className="bg-white shadow-sm border-b border-gray-200 sticky top-0 z-50">
        <nav className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8" aria-label="Main navigation">
          <div className="flex h-16 items-center justify-between">
            <div className="flex items-center">
              <Link to="/" className="flex items-center space-x-2" aria-label="LinkDrop Home">
                <svg className="h-8 w-8 text-primary-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M13.828 10.172a4 4 0 00-5.656 0l-4 4a4 4 0 105.656 5.656l1.102-1.101m-.758-4.899a4 4 0 005.656 0l4-4a4 4 0 00-5.656-5.656l-1.1 1.1" />
                </svg>
                <span className="text-xl font-bold text-gray-900">LinkDrop</span>
              </Link>
            </div>

            {/* Desktop Navigation */}
            <div className="hidden md:flex md:items-center md:space-x-4">
              {user && navigation.map((item) => (
                <Link
                  key={item.name}
                  to={item.href}
                  className={`px-3 py-2 rounded-lg text-sm font-medium transition-colors ${
                    location.pathname === item.href
                      ? 'bg-primary-50 text-primary-700'
                      : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900'
                  }`}
                  onClick={item.onClick}
                >
                  {item.icon && <item.icon className="w-4 h-4 mr-2" />}
                  {item.name}
                </Link>
              ))}
              {user && (
                <div className="flex items-center space-x-4 ml-4">
                  <span className="text-sm text-gray-600">{user.email}</span>
                  <button
                    onClick={logout}
                    className="px-3 py-2 text-sm font-medium text-gray-600 hover:text-gray-900 hover:bg-gray-100 rounded-lg transition-colors"
                  >
                    Log out
                  </button>
                </div>
              )}
              {!user && (
                <div className="flex items-center space-x-3">
                  <Link to="/login" className="px-3 py-2 text-sm font-medium text-gray-600 hover:text-gray-900 hover:bg-gray-100 rounded-lg transition-colors">
                    Log in
                  </Link>
                  <Link to="/register" className="btn-primary text-sm">
                    Sign up
                  </Link>
                </div>
              )}
            </div>

            {/* Mobile Menu Button */}
            <div className="md:hidden">
              <button
                type="button"
                className="inline-flex items-center justify-center p-2 rounded-lg text-gray-600 hover:text-gray-900 hover:bg-gray-100 focus:outline-none focus:ring-2 focus:ring-primary-500"
                onClick={() => setMobileMenuOpen(!mobileMenuOpen)}
                aria-expanded={mobileMenuOpen}
                aria-controls="mobile-menu"
                aria-label="Toggle navigation menu"
              >
                {mobileMenuOpen ? <X className="h-6 w-6" /> : <Menu className="h-6 w-6" />}
              </button>
            </div>
          </div>
        </nav>

        {/* Mobile Navigation */}
        {mobileMenuOpen && (
          <div className="md:hidden" id="mobile-menu">
            <div className="px-2 pt-2 pb-3 space-y-1">
              {user && navigation.map((item) => (
                <Link
                  key={item.name}
                  to={item.href}
                  className={`block px-3 py-2 rounded-lg text-base font-medium ${
                    location.pathname === item.href
                      ? 'bg-primary-50 text-primary-700'
                      : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900'
                  }`}
                  onClick={() => setMobileMenuOpen(false)}
                >
                  {item.icon && <item.icon className="w-5 h-5 mr-3 inline-block" />}
                  {item.name}
                </Link>
              ))}
              {user && (
                <div className="pt-4 border-t border-gray-200">
                  <div className="px-3 py-2 text-sm text-gray-600">{user.email}</div>
                  <button
                    onClick={() => { logout(); setMobileMenuOpen(false); }}
                    className="w-full px-3 py-2 text-left text-base font-medium text-gray-600 hover:text-gray-900 hover:bg-gray-100 rounded-lg"
                  >
                    <LogOut className="w-5 h-5 mr-3 inline-block" />
                    Log out
                  </button>
                </div>
              )}
              {!user && (
                <div className="pt-4 border-t border-gray-200 space-y-2">
                  <Link to="/login" className="block px-3 py-2 text-base font-medium text-gray-600 hover:text-gray-900 hover:bg-gray-100 rounded-lg" onClick={() => setMobileMenuOpen(false)}>
                    Log in
                  </Link>
                  <Link to="/register" className="block px-3 py-2 text-base font-medium text-white bg-primary-600 hover:bg-primary-700 rounded-lg text-center" onClick={() => setMobileMenuOpen(false)}>
                    Sign up
                  </Link>
                </div>
              )}
            </div>
          </div>
        )}
      </header>

      {/* Main Content */}
      <main className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8 py-8">
        <Outlet />
      </main>

      {/* Footer */}
      <footer className="bg-white border-t border-gray-200 mt-auto">
        <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8 py-8">
          <div className="grid grid-cols-1 md:grid-cols-4 gap-8">
            <div>
              <h3 className="text-sm font-semibold text-gray-900">LinkDrop</h3>
              <p className="mt-2 text-sm text-gray-600">Privacy-first URL shortener with end-to-end encryption.</p>
            </div>
            <div>
              <h3 className="text-sm font-semibold text-gray-900">Features</h3>
              <ul className="mt-2 space-y-1 text-sm text-gray-600">
                <li>Quick Links</li>
                <li>Private Links (E2EE)</li>
                <li>Link Analytics</li>
                <li>Custom Aliases</li>
              </ul>
            </div>
            <div>
              <h3 className="text-sm font-semibold text-gray-900">Legal</h3>
              <ul className="mt-2 space-y-1 text-sm text-gray-600">
                <li><a href="/privacy" className="hover:text-primary-600">Privacy Policy</a></li>
                <li><a href="/terms" className="hover:text-primary-600">Terms of Service</a></li>
                <li><a href="/abuse" className="hover:text-primary-600">Report Abuse</a></li>
              </ul>
            </div>
            <div>
              <h3 className="text-sm font-semibold text-gray-900">Resources</h3>
              <ul className="mt-2 space-y-1 text-sm text-gray-600">
                <li><a href="https://github.com/linkdrop" className="hover:text-primary-600" target="_blank" rel="noopener">GitHub</a></li>
                <li><a href="/docs" className="hover:text-primary-600">Documentation</a></li>
                <li><a href="/api" className="hover:text-primary-600">API Reference</a></li>
              </ul>
            </div>
          </div>
          <div className="mt-8 border-t border-gray-200 pt-8 text-center text-sm text-gray-600">
            <p>&copy; {new Date().getFullYear()} LinkDrop. All rights reserved.</p>
          </div>
        </div>
      </footer>
    </div>
  )
}