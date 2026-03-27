import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { AuthContext } from '../context/auth-context';
import { ProtectedRoute } from './ProtectedRoute';

function renderProtectedRoute(user) {
  return render(
    <AuthContext.Provider value={{ user, token: null, login: vi.fn(), logout: vi.fn(), loading: false }}>
      <MemoryRouter initialEntries={['/admin']}>
        <Routes>
          <Route
            path="/admin"
            element={
              <ProtectedRoute>
                <div>Protected Content</div>
              </ProtectedRoute>
            }
          />
          <Route path="/login" element={<LoginProbe />} />
        </Routes>
      </MemoryRouter>
    </AuthContext.Provider>,
  );
}

function LoginProbe() {
  const location = useLocation();

  return <div>Login Page:{location.state?.from?.pathname || 'missing-from'}</div>;
}

describe('ProtectedRoute', () => {
  it('redirects unauthenticated users to /login and preserves the attempted location', () => {
    renderProtectedRoute(null);

    expect(screen.getByText('Login Page:/admin')).toBeInTheDocument();
  });

  it('renders children when a user is present', () => {
    renderProtectedRoute({ id: 1, username: 'admin', role: 'admin' });

    expect(screen.getByText('Protected Content')).toBeInTheDocument();
  });
});
