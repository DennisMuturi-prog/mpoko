export type UserRole = 'sex_worker' | 'sex_enjoyer';

export type VerificationStatus = 'unverified' | 'pending' | 'verified' | 'needs_review' | 'rejected';

export type WorkerAvailability = 'offline' | 'online' | 'busy';

export interface AuthUser {
    id: number;
    display_name: string;
    role: UserRole;
    is_admin: boolean;
    age: number;
}

export interface FlashMessages {
    status: string | null;
    error: string | null;
}

export interface SharedProps {
    name: string;
    auth: {
        user: AuthUser | null;
    };
    flash: FlashMessages;
    [key: string]: unknown;
}

export interface SexWorkerProfile {
    id: number;
    user_id: number;
    bio: string;
    verification_status: VerificationStatus;
    verification_locked_underage: boolean;
    verified_at: string | null;
    verified_birth_year: number | null;
    availability: WorkerAvailability;
    last_seen_at: string | null;
    created_at: string;
    updated_at: string;
}
