import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import UserManagement from './UserManagement';
import { AuthContext } from './context/auth-context';
import { adminFetch } from './adminApi';

vi.mock('./adminApi', () => ({
  adminFetch: vi.fn(),
}));

function renderUserManagement(user = { id: 1, username: 'admin', role: 'admin' }) {
  return render(
    <AuthContext.Provider
      value={{ user, token: 'jwt-token', login: vi.fn(), logout: vi.fn(), loading: false }}
    >
      <UserManagement />
    </AuthContext.Provider>,
  );
}

function jsonResponse(data) {
  return {
    ok: true,
    json: async () => data,
  };
}

describe('UserManagement', () => {
  it('fetches /api/admin/users on mount', async () => {
    adminFetch.mockResolvedValueOnce(
      jsonResponse([{ id: 1, username: 'primary-admin', role: 'admin', created_at: '2026-01-01T00:00:00Z' }]),
    );

    renderUserManagement();

    expect(screen.getByText('Loading users...')).toBeInTheDocument();
    expect(await screen.findByText('primary-admin')).toBeInTheDocument();
    expect(adminFetch).toHaveBeenCalledWith('/api/admin/users');
  });

  it('changing the role select sends PATCH and refreshes the list', async () => {
    adminFetch
      .mockResolvedValueOnce(
        jsonResponse([{ id: 1, username: 'editor-user', role: 'reader', created_at: '2026-01-01T00:00:00Z' }]),
      )
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce(
        jsonResponse([{ id: 1, username: 'editor-user', role: 'editor', created_at: '2026-01-01T00:00:00Z' }]),
      );

    renderUserManagement();

    const select = await screen.findByDisplayValue('reader');
    const user = userEvent.setup();
    await user.selectOptions(select, 'editor');

    await waitFor(() => {
      expect(adminFetch).toHaveBeenNthCalledWith(
        2,
        '/api/admin/users/1/role',
        expect.objectContaining({
          method: 'PATCH',
          body: JSON.stringify({ role: 'editor' }),
        }),
      );
    });

    await waitFor(() => {
      expect(adminFetch).toHaveBeenNthCalledWith(3, '/api/admin/users');
    });

    expect(await screen.findByDisplayValue('editor')).toBeInTheDocument();
    expect(screen.getByText('User role updated successfully.')).toBeInTheDocument();
  });
});
