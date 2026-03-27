import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import Login from './Login';
import { AuthContext } from './context/auth-context';

function renderLogin({ login = vi.fn(), initialEntries = ['/login'] } = {}) {
  return {
    login,
    ...render(
      <AuthContext.Provider value={{ user: null, token: null, login, logout: vi.fn(), loading: false }}>
        <MemoryRouter initialEntries={initialEntries}>
          <Routes>
            <Route path="/login" element={<Login />} />
            <Route path="/admin" element={<div>Admin Home</div>} />
            <Route path="/admin/users" element={<div>Users Page</div>} />
          </Routes>
        </MemoryRouter>
      </AuthContext.Provider>,
    ),
  };
}

describe('Login', () => {
  it('posts to /api/auth/login with username and password JSON and redirects to /admin by default', async () => {
    const loginSpy = vi.fn();
    const authResponse = {
      token: 'jwt-token',
      user: { id: 1, username: 'admin', role: 'admin' },
    };

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => authResponse,
      }),
    );

    renderLogin({ login: loginSpy });

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(/username/i), 'admin');
    await user.type(screen.getByLabelText(/password/i), 'secret');
    await user.click(screen.getByRole('button', { name: /login/i }));

    await waitFor(() => expect(loginSpy).toHaveBeenCalledWith(authResponse));
    expect(fetch).toHaveBeenCalledWith('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'secret' }),
    });
    expect(await screen.findByText('Admin Home')).toBeInTheDocument();
  });

  it('redirects to the originally requested protected route after a successful login', async () => {
    const authResponse = {
      token: 'jwt-token',
      user: { id: 1, username: 'editor', role: 'editor' },
    };

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => authResponse,
      }),
    );

    renderLogin({
      login: vi.fn(),
      initialEntries: [{ pathname: '/login', state: { from: { pathname: '/admin/users' } } }],
    });

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(/username/i), 'editor');
    await user.type(screen.getByLabelText(/password/i), 'secret');
    await user.click(screen.getByRole('button', { name: /login/i }));

    expect(await screen.findByText('Users Page')).toBeInTheDocument();
  });

  it('shows a clear error message when login fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: false,
        status: 401,
      }),
    );

    renderLogin();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(/username/i), 'admin');
    await user.type(screen.getByLabelText(/password/i), 'wrong-password');
    await user.click(screen.getByRole('button', { name: /login/i }));

    expect(await screen.findByText('Invalid username or password')).toBeInTheDocument();
  });
});
