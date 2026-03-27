import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import ChapterEditor from './ChapterEditor';
import { adminFetch } from './adminApi';

vi.mock('./adminApi', () => ({
  adminFetch: vi.fn(),
}));

describe('ChapterEditor', () => {
  it('loads chapter content and saves the edited payload', async () => {
    adminFetch
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          chapter: {
            id: 'chapter-1',
            novel_id: 'novel-1',
            chapter_number: 8,
            title: 'Old Title',
            status: 'completed',
            error_log: null,
          },
          raw_content: '原始内容',
          translated_content: 'Old translated content',
        }),
      })
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({ saved: true, chapter_id: 'chapter-1' }),
      });

    const onBack = vi.fn();
    const user = userEvent.setup();

    render(<ChapterEditor chapterId="chapter-1" onBack={onBack} />);

    expect(await screen.findByDisplayValue('Old Title')).toBeInTheDocument();
    expect(screen.getByDisplayValue('原始内容')).toHaveAttribute('readonly');
    expect(screen.getByDisplayValue('Old translated content')).toBeInTheDocument();

    await user.clear(screen.getByLabelText('Translated Title'));
    await user.type(screen.getByLabelText('Translated Title'), 'Updated Title');

    await user.clear(screen.getByLabelText('Translated Content'));
    await user.type(screen.getByLabelText('Translated Content'), 'Updated translated chapter body');

    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() => {
      expect(adminFetch).toHaveBeenNthCalledWith(2, '/api/admin/chapters/chapter-1', {
        method: 'PUT',
        body: JSON.stringify({
          title: 'Updated Title',
          translated_content: 'Updated translated chapter body',
        }),
      });
    });

    expect(await screen.findByText('Chapter saved.')).toBeInTheDocument();
    expect(screen.getByText('completed')).toBeInTheDocument();
  });
});
