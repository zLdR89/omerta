import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ActionMenu, InfoTip, Select } from './ui';

describe('InfoTip', () => {
  it('opens and closes accessible popover on click and Escape', () => {
    render(<InfoTip title="PII Modes" text="Strict redacts personal data." />);
    const trigger = screen.getByRole('button', { name: 'PII Modes' });
    expect(screen.queryByRole('dialog')).toBeNull();

    fireEvent.click(trigger);
    const dialog = screen.getByRole('dialog');
    expect(dialog.textContent).toContain('Strict redacts personal data.');

    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

describe('ActionMenu', () => {
  it('opens dropdown and triggers item callback', () => {
    const onRule = vi.fn();
    render(
      <ActionMenu
        label="Row actions"
        items={[
          { label: 'Create Rule', onClick: onRule },
          { label: 'Mark Transfer', onClick: vi.fn() },
        ]}
      />
    );
    const trigger = screen.getByRole('button', { name: 'Row actions' });
    fireEvent.click(trigger);
    const menuItem = screen.getByRole('menuitem', { name: 'Create Rule' });
    fireEvent.click(menuItem);
    expect(onRule).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('menu')).toBeNull();
  });
});

describe('Select', () => {
  it('renders custom appearance-none select with options', () => {
    render(
      <Select aria-label="Workspace">
        <option value="a">Personal</option>
        <option value="b">Business</option>
      </Select>
    );
    const select = screen.getByLabelText('Workspace') as HTMLSelectElement;
    expect(select.className).toContain('appearance-none');
    expect(select.options).toHaveLength(2);
  });
});
