import React from "react";

export interface ConfirmModalProps {
  title: string;
  onConfirm?: () => void;
  onCancel: () => void;
  cancelText?: string;
  confirmText?: string;
}

export function ConfirmModal({ title, onConfirm, onCancel, cancelText = "Cancel", confirmText = "Confirm" }: ConfirmModalProps) {
  return (
    <div className="modal-backdrop">
      <div className="modal">
        <h3 style={{ margin: '0 0 1.5rem', fontSize: '1.1rem' }}>{title}</h3>
        <div className="form-actions" style={{ marginTop: '1.5rem', paddingTop: '1rem', borderTop: '1px solid var(--line)', display: 'flex', justifyContent: 'flex-end', gap: '0.5rem' }}>
          <button className="ghost" type="button" autoFocus onClick={onCancel}>
            {onConfirm ? cancelText : confirmText}
          </button>
          {onConfirm && (
            <button type="button" style={{ background: 'var(--danger)', color: '#fff' }} onClick={() => { onConfirm(); onCancel(); }}>
              {confirmText}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
