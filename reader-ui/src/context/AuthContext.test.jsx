import React, { useContext } from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { AuthProvider } from './AuthContext';
import { AuthContext } from './auth-context';

function AuthConsumer() {
  const { user, token, login, logout, loading } = useContext(AuthContext);

  return (
    <div>
      <div data-testid="username">{user?.username || 'anonymous'}</div>
      <div data-testid="role">{user?.role || 'none'}</div>
      <div data-testid="token">{token || 'missing-token'}</div>
      <div data-testid="loading">{String(loading)}</div>
      <button
        onClick={() =>
          login({
            token: 'jwt-token',
            user: { id: 1, username: 'alice', role: 'admin' },
          })
        }
      >
        login
      </button>
      <button onClick={logout}>logout</button>
    </div>
  );
}

describe('AuthContext', () => {
  it('initializes from localStorage correctly', () => {
    localStorage.setItem('user', JSON.stringify({ id: 1, username: 'persisted-user', role: 'editor' }));
    localStorage.setItem('token', 'persisted-token');

    render(
      <AuthProvider>
        <AuthConsumer />
      </AuthProvider>,
    );

    expect(screen.getByTestId('username')).toHaveTextContent('persisted-user');
    expect(screen.getByTestId('role')).toHaveTextContent('editor');
    expect(screen.getByTestId('token')).toHaveTextContent('persisted-token');
    expect(screen.getByTestId('loading')).toHaveTextContent('false');
  });

  it('login stores token and user in localStorage and updates context state', async () => {
    const user = userEvent.setup();

    render(
      <AuthProvider>
        <AuthConsumer />
      </AuthProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'login' }));

    expect(screen.getByTestId('username')).toHaveTextContent('alice');
    expect(screen.getByTestId('role')).toHaveTextContent('admin');
    expect(screen.getByTestId('token')).toHaveTextContent('jwt-token');
    expect(localStorage.getItem('token')).toBe('jwt-token');
    expect(JSON.parse(localStorage.getItem('user'))).toEqual({
      id: 1,
      username: 'alice',
      role: 'admin',
    });
  });

  it('logout clears state and localStorage', async () => {
    const user = userEvent.setup();

    localStorage.setItem('user', JSON.stringify({ id: 1, username: 'persisted-user', role: 'editor' }));
    localStorage.setItem('token', 'persisted-token');

    render(
      <AuthProvider>
        <AuthConsumer />
      </AuthProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'logout' }));

    expect(screen.getByTestId('username')).toHaveTextContent('anonymous');
    expect(screen.getByTestId('role')).toHaveTextContent('none');
    expect(screen.getByTestId('token')).toHaveTextContent('missing-token');
    expect(localStorage.getItem('user')).toBeNull();
    expect(localStorage.getItem('token')).toBeNull();
  });
});
