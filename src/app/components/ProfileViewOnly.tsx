import React, { useEffect, useState } from 'react';

const ProfileViewOnly: React.FC = () => {
  const [currentUserId, setCurrentUserId] = useState<string | null>(null);
  const [userId, setUserId] = useState<string>('');
  const [user, setUser] = useState<User | null>(null);

  useEffect(() => {
    async function loadData() {
      try {
        const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
        // Get current user ID
        const meRes = await fetch(`${backendUrl}/api/users/me`, {
          credentials: "include",
        });
        if (meRes.ok) {
          const meData = await meRes.json();
          setCurrentUserId(meData.id);
          // After setting currentUserId, check following status
          await checkFollowingStatus();
        }

        // 1) Fetch user data
        const uRes = await fetch(`${backendUrl}/api/users/${userId}`, {
          credentials: "include",
        });
        if (!uRes.ok) throw new Error("User not found");
        const uData: User = await uRes.json();
        setUser(uData);

        // 2) Fetch posts by this user
        const pRes = await fetch(`${backendUrl}/api/posts?userId=${userId}`, {
          credentials: "include",
        });

        if (uRes.ok) {
          const uData = await uRes.json();
          // Handle user data
        }
      } catch (error) {
        console.error('Error loading data:', error);
      }
    }

    loadData();
  }, [userId]);

  return (
    <div>
      {/* Render your component content here */}
    </div>
  );
};

export default ProfileViewOnly; 