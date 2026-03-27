import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi, beforeEach } from 'vitest';
import AddNovel from './AddNovel';
import { adminFetch } from './adminApi';
import { AuthContext } from './context/auth-context';

vi.mock('./adminApi', () => ({
  adminFetch: vi.fn(),
}));

function renderAddNovel(role) {
  return render(
    <AuthContext.Provider
      value={{
        user: { id: 1, username: role, role },
        token: 'jwt-token',
        login: vi.fn(),
        logout: vi.fn(),
        loading: false,
      }}
    >
      <AddNovel />
    </AuthContext.Provider>,
  );
}

describe('AddNovel role-aware rendering', () => {
  beforeEach(() => {
    adminFetch.mockReset();
  });
  it('editor does not see create controls', () => {
    renderAddNovel('editor');

    expect(screen.getByText('Novel creation is available to admins only.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Create Novel' })).not.toBeInTheDocument();
  });

  it('admin sees create controls', () => {
    renderAddNovel('admin');

    expect(screen.getByRole('button', { name: 'Create Novel' })).toBeInTheDocument();
  });

  it('preserves decimal chapter numbers when submitting chapters', async () => {
    adminFetch
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({ id: 'novel-1' }),
      })
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({ inserted: 1, skipped: 0 }),
      });

    renderAddNovel('admin');

    const user = userEvent.setup();
    const [titleChineseInput, titleEnglishInput, sourceUrlInput] = screen.getAllByRole('textbox');
    await user.type(titleChineseInput, '中文标题');
    await user.type(titleEnglishInput, 'English Title');
    await user.type(sourceUrlInput, 'https://example.com/novel');
    await user.click(screen.getByRole('button', { name: 'Create Novel' }));

    const chapterNumberInput = await screen.findByRole('spinbutton');
    expect(chapterNumberInput).toHaveAttribute('step', 'any');

    fireEvent.change(chapterNumberInput, { target: { value: '12.5' } });
    await user.type(screen.getByPlaceholderText('Chapter source URL'), 'https://example.com/chapters/12-5');
    await user.click(screen.getByRole('button', { name: 'Submit Chapters' }));

    await waitFor(() => expect(adminFetch).toHaveBeenCalledTimes(2));

    const [, submitOptions] = adminFetch.mock.calls[1];
    const requestBody = JSON.parse(submitOptions.body);
    expect(requestBody.chapters[0].chapter_number).toBe(12.5);
  });
});
