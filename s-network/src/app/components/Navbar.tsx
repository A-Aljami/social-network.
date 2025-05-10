"use client";

import React, { useEffect, useState, useRef } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Bell, Home, User, Users, MessageSquare, MessageCircle } from "./icons";

export default function Navbar() {
  const router = useRouter();
  const pathname = usePathname();
  const [isLoggedIn, setIsLoggedIn] = useState(false);
  const [loading, setLoading] = useState(true);
  const [invitationCount, setInvitationCount] = useState(0);
  const [wsConnected, setWsConnected] = useState(false);
  const wsRef = useRef<WebSocket | null>(null);

  useEffect(() => {
    // Check authentication status
    const checkAuth = async () => {
      try {
        // Use the backend API directly
        const backendUrl =
          process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
        console.log("Checking auth status at:", `${backendUrl}/api/auth/check`);

        const response = await fetch(`${backendUrl}/api/auth/check`, {
          method: "GET",
          credentials: "include", // Include cookies in the request
        });

        if (response.ok) {
          const data = await response.json();
          setIsLoggedIn(data.authenticated === true);
          
          // If logged in, check for invitations and connect to WebSocket
          if (data.authenticated === true) {
            fetchInvitations();
            connectToNotificationsWS();
          }
        } else {
          setIsLoggedIn(false);
        }
      } catch (error) {
        console.error("Auth check error:", error);
        setIsLoggedIn(false);
      } finally {
        setLoading(false);
      }
    };

    checkAuth();

    // Add event listener for resetting invitation count
    const handleResetInvitationCount = () => {
      setInvitationCount(0);
    };

    document.addEventListener('resetInvitationCount', handleResetInvitationCount);

    return () => {
      // Clean up WebSocket connection when component unmounts
      if (wsRef.current) {
        wsRef.current.close();
      }
      // Remove event listener
      document.removeEventListener('resetInvitationCount', handleResetInvitationCount);
    };
  }, [pathname]);

  const connectToNotificationsWS = () => {
    // Close existing connection if any
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.close();
    }

    const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
    const ws = new WebSocket(`ws://${backendUrl.replace(/^https?:\/\//, '')}/api/notifications/ws`);
    wsRef.current = ws;

    ws.onopen = () => {
      console.log("Navbar: Notifications WebSocket connected");
      setWsConnected(true);
    };

    ws.onmessage = (event) => {
      try {
        const notification = JSON.parse(event.data);
        
        // Handle invitation notifications
        if (notification.type === "invitation") {
          console.log("Received invitation notification:", notification);
          // Increment invitation count
          setInvitationCount(prev => prev + 1);
        }
      } catch (err) {
        console.error("Error parsing notification:", err);
      }
    };

    ws.onerror = (error) => {
      console.error("WebSocket error:", error);
      setWsConnected(false);
    };

    ws.onclose = () => {
      console.log("Notifications WebSocket closed");
      setWsConnected(false);
      
      // Try to reconnect after a delay
      setTimeout(() => {
        if (document.visibilityState !== "hidden" && isLoggedIn) {
          connectToNotificationsWS();
        }
      }, 3000);
    };
  };

  const fetchInvitations = async () => {
    try {
      const backendUrl =
        process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
      const response = await fetch(`${backendUrl}/api/user/invitations`, {
        credentials: "include",
      });
      
      if (response.ok) {
        const data = await response.json();
        setInvitationCount(data.length);
      }
    } catch (error) {
      console.error("Error fetching invitations:", error);
    }
  };

  const handleLogout = async () => {
    try {
      // Use the backend API directly
      const backendUrl =
        process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";

      console.log("Attempting logout at:", `${backendUrl}/api/logout`);

      await fetch(`${backendUrl}/api/logout`, {
        method: "POST",
        credentials: "include", // Include cookies in the request
      });

      setIsLoggedIn(false);

      // If already on home page, refresh the page
      if (pathname === "/") {
        window.location.reload();
      } else {
        // If on other pages, redirect to home page
        router.push("/");
      }
    } catch (error) {
      console.error("Error logging out:", error);
    }
  };

  const navigationItems = [
    { name: "Home", href: "/", icon: <Home className="h-5 w-5" /> },
    { name: "Profile", href: "/profile", icon: <User className="h-5 w-5" /> },
    { name: "Friends", href: "/friends", icon: <Users className="h-5 w-5" /> },
    { name: "Chats", href: "/chats", icon: <MessageSquare className="h-5 w-5" /> },
    { name: "Improved Chat", href: "/chat/improved", icon: <MessageCircle className="h-5 w-5" /> },
    // ... other items ...
  ];

  if (loading) {
    return (
      <nav className="bg-white shadow">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
          <div className="flex justify-between h-16">
            <div className="flex-shrink-0 flex items-center">
              <Link href="/" className="text-xl font-bold text-indigo-600">
                S-Network
              </Link>
            </div>
          </div>
        </div>
      </nav>
    );
  }

  return (
    <nav className="bg-white shadow">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        <div className="flex justify-between h-16">
          <div className="flex-shrink-0 flex items-center">
            <Link href="/" className="text-xl font-bold text-indigo-600">
              S-Network
            </Link>
          </div>

          <div className="flex items-center">
            {isLoggedIn ? (
              <>
                <Link
                  href="/"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium ${
                    pathname === "/"
                      ? "bg-indigo-100 text-indigo-700"
                      : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  Home
                </Link>
                <Link
                  href="/dashboard"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium ${
                    pathname === "/dashboard"
                      ? "bg-indigo-100 text-indigo-700"
                      : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  Dashboard
                </Link>
                <Link
                  href="/posts"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium ${
                    pathname === "/posts" || pathname.startsWith("/posts/")
                      ? "bg-indigo-100 text-indigo-700"
                      : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  Posts
                </Link>
                <Link
                  href="/chats"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium ${
                  pathname.startsWith("/chats")
                    ? "bg-indigo-100 text-indigo-700"
                    : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  Chat
                </Link>
                <Link
                  href="/group"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium ${
                  pathname === "/group" || pathname.startsWith("/group/")
                    ? "bg-indigo-100 text-indigo-700"
                    : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  Group
                </Link>
                <Link
                  href="/invitations"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium relative ${
                    pathname === "/invitations"
                      ? "bg-indigo-100 text-indigo-700"
                      : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  <div className="flex items-center">
                    <Bell className="h-5 w-5 mr-1" />
                    Invitations
                    {invitationCount > 0 && (
                      <span className="absolute -top-1 -right-1 bg-red-500 text-white text-xs rounded-full h-5 w-5 flex items-center justify-center">
                        {invitationCount}
                      </span>
                    )}
                  </div>
                </Link>
                <Link
                  href="/profile"
                  className={`px-3 py-2 mx-2 rounded-md text-sm font-medium ${
                  pathname === "/profile"
                    ? "bg-indigo-100 text-indigo-700"
                    : "text-gray-700 hover:bg-gray-100"
                  }`}
                >
                  Profile
                </Link>
                <button
                  onClick={handleLogout}
                  className="px-3 py-2 mx-2 rounded-md text-sm font-medium text-red-600 hover:bg-red-50"
                >
                  Logout
                </button>
              </>
            ) : (
              pathname !== "/login" &&
              pathname !== "/register" && (
                <>
                </>
              )
            )}
          </div>
        </div>
      </div>
    </nav>
  );
}
